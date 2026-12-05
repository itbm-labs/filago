package schema

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/storage"

	"github.com/itbm-labs/filago/wire"
)

const (
	// DefaultTempPrefix is the staging directory prefix for temporary uploads.
	DefaultTempPrefix = "filago-tmp"
)

var (
	// ErrUploadTokenInvalid indicates a malformed or tampered upload token.
	ErrUploadTokenInvalid = errors.New("filago/schema: invalid upload token")
	// ErrUploadOwnerMismatch indicates another user attempted to commit or preview a staged upload.
	ErrUploadOwnerMismatch = errors.New("filago/schema: upload token owner mismatch")
	// ErrUploadExpired indicates a staged upload token has expired.
	ErrUploadExpired = errors.New("filago/schema: upload token expired")
	// ErrUploadTooLarge indicates the staged file exceeded MaxBytes.
	ErrUploadTooLarge = errors.New("filago/schema: uploaded file exceeds maximum size")
	// ErrUploadDisallowedMIME indicates the file MIME type is not permitted.
	ErrUploadDisallowedMIME = errors.New("filago/schema: uploaded MIME type is not allowed")
)

// TempUploadStager isolates uploaded files in filago-tmp/ until form submission commits them.
type TempUploadStager interface {
	Stage(ctx context.Context, ownerID string, filename string, mime string, r io.Reader) (token string, meta wire.FileMeta, err error)
	Commit(ctx context.Context, ownerID string, token string, destDisk string, destDir string) (finalPath string, err error)
	DeleteTemp(ctx context.Context, ownerID string, token string) error
}

// UploadPreviewer is optionally implemented by TempUploadStager to authorize and stream previews.
type UploadPreviewer interface {
	Preview(ctx context.Context, ownerID string, token string) (io.ReadCloser, wire.FileMeta, error)
}

// UploadPruner is optionally implemented by TempUploadStager for filago:prune-tmp-uploads.
type UploadPruner interface {
	PruneExpired(ctx context.Context, olderThan time.Duration) (int, error)
}

type uploadTokenClaims struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner"`
	TempPath  string `json:"path"`
	Name      string `json:"name"`
	MIME      string `json:"mime"`
	SizeBytes int64  `json:"size"`
	ExpiresAt int64  `json:"exp"`
}

// DiskUploadStager implements two-phase upload staging over go.laravel.com/storage.Disk
// with HMAC-SHA256 owner-bound tokens.
type DiskUploadStager struct {
	disk           *storage.Disk
	diskResolver   func(ctx context.Context, name string) *storage.Disk
	secret         []byte
	tempPrefix     string
	previewBaseURL string
	ttl            time.Duration
	maxBytes       int64
	allowedMIMEs   map[string]struct{}
	now            func() time.Time
}

// UploadStagerOption customizes DiskUploadStager.
type UploadStagerOption func(*DiskUploadStager)

// WithUploadTTL sets how long staged files remain valid before expiry/pruning.
func WithUploadTTL(ttl time.Duration) UploadStagerOption {
	return func(s *DiskUploadStager) {
		if ttl > 0 {
			s.ttl = ttl
		}
	}
}

// WithUploadMaxBytes caps staged upload size in bytes (default 16 MiB).
func WithUploadMaxBytes(n int64) UploadStagerOption {
	return func(s *DiskUploadStager) {
		if n > 0 {
			s.maxBytes = n
		}
	}
}

// WithAllowedMIMEs restricts staged uploads to the provided MIME types (exact or prefix like "image/*").
func WithAllowedMIMEs(mimes ...string) UploadStagerOption {
	return func(s *DiskUploadStager) {
		s.allowedMIMEs = make(map[string]struct{}, len(mimes))
		for _, m := range mimes {
			s.allowedMIMEs[strings.ToLower(strings.TrimSpace(m))] = struct{}{}
		}
	}
}

// WithPreviewBaseURL configures the URL prefix emitted in FileMeta.PreviewURL.
func WithPreviewBaseURL(baseURL string) UploadStagerOption {
	return func(s *DiskUploadStager) {
		s.previewBaseURL = strings.TrimSuffix(baseURL, "/")
	}
}

// WithUploadClock overrides the clock for testing expiry and pruning.
func WithUploadClock(now func() time.Time) UploadStagerOption {
	return func(s *DiskUploadStager) {
		if now != nil {
			s.now = now
		}
	}
}

// WithDiskResolver resolves named destination disks during Commit.
func WithDiskResolver(fn func(ctx context.Context, name string) *storage.Disk) UploadStagerOption {
	return func(s *DiskUploadStager) {
		s.diskResolver = fn
	}
}

// NewDiskUploadStager creates a signed two-phase TempUploadStager backed by a Laravel Go storage disk.
// It panics if secret is empty, because unsigned upload tokens would let any user
// commit another user's staged files.
func NewDiskUploadStager(disk *storage.Disk, secret []byte, opts ...UploadStagerOption) *DiskUploadStager {
	if len(secret) == 0 {
		panic("filago/schema: upload signing secret must not be empty")
	}
	keyCopy := make([]byte, len(secret))
	copy(keyCopy, secret)
	s := &DiskUploadStager{
		disk:       disk,
		secret:     keyCopy,
		tempPrefix: DefaultTempPrefix,
		ttl:        2 * time.Hour,
		maxBytes:   16 << 20, // 16 MiB
		now:        time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Stage writes an uploaded stream into filago-tmp/ and returns an owner-bound HMAC token.
func (s *DiskUploadStager) Stage(ctx context.Context, ownerID string, filename string, mime string, r io.Reader) (string, wire.FileMeta, error) {
	if !s.isMIMEAllowed(mime) {
		return "", wire.FileMeta{}, ErrUploadDisallowedMIME
	}

	limited := io.LimitReader(r, s.maxBytes+1)
	buf, err := io.ReadAll(limited)
	if err != nil {
		return "", wire.FileMeta{}, fmt.Errorf("filago/schema: read upload: %w", err)
	}
	if int64(len(buf)) > s.maxBytes {
		return "", wire.FileMeta{}, ErrUploadTooLarge
	}

	safeName := sanitizeFilename(filename)
	id := uuid.NewString()
	ext := filepath.Ext(safeName)
	tempPath := path.Join(s.tempPrefix, id+ext)

	disk := s.resolveDisk(ctx, "")
	if err := disk.Put(ctx, tempPath, buf); err != nil {
		return "", wire.FileMeta{}, fmt.Errorf("filago/schema: stage file: %w", err)
	}

	claims := uploadTokenClaims{
		ID:        id,
		OwnerID:   ownerID,
		TempPath:  tempPath,
		Name:      safeName,
		MIME:      mime,
		SizeBytes: int64(len(buf)),
		ExpiresAt: s.now().Add(s.ttl).Unix(),
	}
	token, err := s.signClaims(claims)
	if err != nil {
		return "", wire.FileMeta{}, err
	}

	meta := wire.FileMeta{
		Name:      safeName,
		SizeBytes: claims.SizeBytes,
		MIME:      mime,
	}
	if s.previewBaseURL != "" {
		meta.PreviewURL = s.previewBaseURL + "/" + token
	}
	return token, meta, nil
}

// Commit verifies token ownership and expiration before promoting the file out of filago-tmp/.
func (s *DiskUploadStager) Commit(ctx context.Context, ownerID string, token string, destDisk string, destDir string) (string, error) {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return "", err
	}

	srcDisk := s.resolveDisk(ctx, "")
	targetDisk := s.resolveDisk(ctx, destDisk)

	ext := filepath.Ext(claims.Name)
	destPath := path.Join(strings.Trim(destDir, "/"), claims.ID+ext)

	if srcDisk == targetDisk {
		if err := srcDisk.Move(ctx, claims.TempPath, destPath); err != nil {
			return "", fmt.Errorf("filago/schema: move staged upload: %w", err)
		}
		return destPath, nil
	}

	if err := srcDisk.MoveToDisk(ctx, claims.TempPath, targetDisk, destPath); err != nil {
		return "", fmt.Errorf("filago/schema: move staged upload across disks: %w", err)
	}
	return destPath, nil
}

// DeleteTemp deletes a staged temporary upload after verifying ownerID matches the token.
func (s *DiskUploadStager) DeleteTemp(ctx context.Context, ownerID string, token string) error {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return err
	}
	return s.resolveDisk(ctx, "").Delete(ctx, claims.TempPath)
}

// Preview verifies ownerID and streams the staged file contents for preview rendering.
func (s *DiskUploadStager) Preview(ctx context.Context, ownerID string, token string) (io.ReadCloser, wire.FileMeta, error) {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return nil, wire.FileMeta{}, err
	}
	disk := s.resolveDisk(ctx, "")
	data, err := disk.GetWithLimit(ctx, claims.TempPath, s.maxBytes)
	if err != nil {
		return nil, wire.FileMeta{}, fmt.Errorf("filago/schema: preview upload: %w", err)
	}
	meta := wire.FileMeta{
		Name:      claims.Name,
		SizeBytes: claims.SizeBytes,
		MIME:      claims.MIME,
	}
	return io.NopCloser(bytes.NewReader(data)), meta, nil
}

// PruneExpired deletes abandoned files under filago-tmp/ older than olderThan.
func (s *DiskUploadStager) PruneExpired(ctx context.Context, olderThan time.Duration) (int, error) {
	disk := s.resolveDisk(ctx, "")
	cutoff := s.now().Add(-olderThan)
	deleted := 0

	for filePath, err := range disk.AllFiles(ctx, s.tempPrefix) {
		if err != nil {
			return deleted, fmt.Errorf("filago/schema: list temp uploads: %w", err)
		}
		modTime, err := disk.LastModified(ctx, filePath)
		if err != nil {
			continue
		}
		if modTime.Before(cutoff) {
			if err := disk.Delete(ctx, filePath); err == nil {
				deleted++
			}
		}
	}
	return deleted, nil
}

func (s *DiskUploadStager) resolveDisk(ctx context.Context, name string) *storage.Disk {
	if name != "" && s.diskResolver != nil {
		if d := s.diskResolver(ctx, name); d != nil {
			return d
		}
	}
	if s.disk != nil {
		if name != "" {
			return s.disk.Disk(name)
		}
		return s.disk
	}
	if name != "" {
		return storage.Use(name)
	}
	return storage.From(ctx)
}

func (s *DiskUploadStager) isMIMEAllowed(mime string) bool {
	if len(s.allowedMIMEs) == 0 {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if _, ok := s.allowedMIMEs[m]; ok {
		return true
	}
	if slash := strings.IndexByte(m, '/'); slash > 0 {
		wildcard := m[:slash] + "/*"
		if _, ok := s.allowedMIMEs[wildcard]; ok {
			return true
		}
	}
	return false
}

func (s *DiskUploadStager) signClaims(claims uploadTokenClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return "up_" + enc + "." + sig, nil
}

func (s *DiskUploadStager) verifyToken(token, expectedOwnerID string) (uploadTokenClaims, error) {
	var zero uploadTokenClaims
	trimmed := strings.TrimPrefix(token, "up_")
	parts := strings.Split(trimmed, ".")
	if len(parts) != 2 {
		return zero, ErrUploadTokenInvalid
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return zero, ErrUploadTokenInvalid
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0]))
	if !hmac.Equal(gotSig, mac.Sum(nil)) {
		return zero, ErrUploadTokenInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return zero, ErrUploadTokenInvalid
	}
	var claims uploadTokenClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return zero, ErrUploadTokenInvalid
	}
	if claims.ExpiresAt <= s.now().Unix() {
		return zero, ErrUploadExpired
	}
	if claims.OwnerID != expectedOwnerID {
		return zero, ErrUploadOwnerMismatch
	}
	return claims, nil
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == "/" {
		return "upload.bin"
	}
	return base
}

// CommitUploads promotes every staged FileUpload token in state to its final
// destination and replaces the token with the committed path. It is called by
// resource Store/Update handlers after server-side validation so abandoned
// temp files remain untouched.
func CommitUploads(ctx context.Context, bp *Blueprint, stager TempUploadStager, ownerID string, state map[string]any) map[string][]string {
	errs := make(map[string][]string)
	if bp == nil || state == nil {
		return errs
	}
	for _, node := range bp.ReactiveNodes() {
		field, ok := node.(*Field)
		if !ok {
			continue
		}
		disk, directory, isUpload := field.UploadTarget()
		if !isUpload || field.Path() == "" {
			continue
		}
		raw, exists := state[field.Path()]
		if !exists || raw == nil {
			continue
		}
		if stager == nil {
			errs[field.Path()] = append(errs[field.Path()], "Upload staging is not configured.")
			continue
		}

		commitOne := func(token string) (string, error) {
			if !strings.HasPrefix(token, "up_") {
				return token, nil
			}
			return stager.Commit(ctx, ownerID, token, disk, directory)
		}

		switch value := raw.(type) {
		case string:
			final, err := commitOne(value)
			if err != nil {
				errs[field.Path()] = append(errs[field.Path()], err.Error())
				continue
			}
			state[field.Path()] = final
		case []string:
			final := make([]string, 0, len(value))
			for _, token := range value {
				path, err := commitOne(token)
				if err != nil {
					errs[field.Path()] = append(errs[field.Path()], err.Error())
					final = nil
					break
				}
				final = append(final, path)
			}
			if final != nil {
				state[field.Path()] = final
			}
		case []any:
			final := make([]string, 0, len(value))
			for _, item := range value {
				token, _ := item.(string)
				path, err := commitOne(token)
				if err != nil {
					errs[field.Path()] = append(errs[field.Path()], err.Error())
					final = nil
					break
				}
				final = append(final, path)
			}
			if final != nil {
				state[field.Path()] = final
			}
		}
	}
	return errs
}
