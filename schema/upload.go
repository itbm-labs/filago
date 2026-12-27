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

	uploadTokenPrefix = "up_"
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

// UploadFilenameCommitter is optionally implemented by TempUploadStager to support
// FileUpload fields that use PreserveFilenames.
type UploadFilenameCommitter interface {
	CommitWithFilename(ctx context.Context, ownerID string, token string, destDisk string, destDir string) (finalPath string, err error)
}

// UploadInspector is optionally implemented by TempUploadStager to verify owner/expiry
// and return signed FileMeta for per-field AcceptedFileTypes and MaxSizeKB validation.
type UploadInspector interface {
	Inspect(ownerID string, token string) (wire.FileMeta, error)
}

// UploadPruner is optionally implemented by TempUploadStager for filago:prune-tmp-uploads.
type UploadPruner interface {
	PruneExpired(ctx context.Context, olderThan time.Duration) (int, error)
}

// CommittedUploadCleaner is optionally implemented by TempUploadStager (including DiskUploadStager)
// to delete committed files when a database transaction rolls back.
type CommittedUploadCleaner interface {
	DeleteCommitted(ctx context.Context, diskName, path string) error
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

// WithAllowedMIMEs sets the MIME types that can be staged (exact or prefix like "image/*").
// Without this option, the stager accepts common documents, images, audio, video, and
// archives, but not types that can run scripts in a browser, such as HTML and SVG.
func WithAllowedMIMEs(mimes ...string) UploadStagerOption {
	return func(s *DiskUploadStager) {
		s.allowedMIMEs = make(map[string]struct{}, len(mimes))
		for _, m := range mimes {
			s.allowedMIMEs[normalizeMIME(m)] = struct{}{}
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
	s := &DiskUploadStager{
		disk:       disk,
		secret:     bytes.Clone(secret),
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
// Actual file content bytes are sniffed with http.DetectContentType so spoofed or
// executable uploads cannot bypass MIME validation.
func (s *DiskUploadStager) Stage(ctx context.Context, ownerID string, filename string, mime string, r io.Reader) (string, wire.FileMeta, error) {
	safeName := sanitizeFilename(filename)

	buf, err := io.ReadAll(io.LimitReader(r, s.maxBytes+1))
	if err != nil {
		return "", wire.FileMeta{}, fmt.Errorf("filago/schema: read upload: %w", err)
	}
	if int64(len(buf)) > s.maxBytes {
		return "", wire.FileMeta{}, ErrUploadTooLarge
	}

	verifiedMIME, err := resolveVerifiedMIME(safeName, mime, buf)
	if err != nil {
		return "", wire.FileMeta{}, err
	}
	if !s.isMIMEAllowed(verifiedMIME) {
		return "", wire.FileMeta{}, ErrUploadDisallowedMIME
	}

	id := uuid.NewString()
	tempPath := path.Join(s.tempPrefix, id+uploadExtension(safeName, verifiedMIME))

	disk := s.resolveDisk(ctx, "")
	if err := disk.Put(ctx, tempPath, buf); err != nil {
		return "", wire.FileMeta{}, fmt.Errorf("filago/schema: stage file: %w", err)
	}

	claims := uploadTokenClaims{
		ID:        id,
		OwnerID:   ownerID,
		TempPath:  tempPath,
		Name:      safeName,
		MIME:      verifiedMIME,
		SizeBytes: int64(len(buf)),
		ExpiresAt: s.now().Add(s.ttl).Unix(),
	}
	token, err := s.signClaims(claims)
	if err != nil {
		return "", wire.FileMeta{}, err
	}

	return token, s.fileMeta(claims, token), nil
}

// Inspect verifies token signature, expiration, and ownerID, returning the verified FileMeta.
func (s *DiskUploadStager) Inspect(ownerID string, token string) (wire.FileMeta, error) {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return wire.FileMeta{}, err
	}
	return s.fileMeta(claims, token), nil
}

// fileMeta returns what the client can know about the staged file of token.
func (s *DiskUploadStager) fileMeta(claims uploadTokenClaims, token string) wire.FileMeta {
	meta := wire.FileMeta{Name: claims.Name, SizeBytes: claims.SizeBytes, MIME: claims.MIME}
	if s.previewBaseURL != "" {
		meta.PreviewURL = s.previewBaseURL + "/" + token
	}
	return meta
}

// Commit verifies token ownership and expiration and copies the file out of filago-tmp/.
// The staged file stays until DeleteTemp or PruneExpired removes it, so that the user can
// submit the form again when the save fails.
func (s *DiskUploadStager) Commit(ctx context.Context, ownerID string, token string, destDisk string, destDir string) (string, error) {
	return s.commit(ctx, ownerID, token, destDisk, destDir, false)
}

// CommitWithFilename behaves like Commit but keeps the file name of the user in a directory
// with a unique name.
func (s *DiskUploadStager) CommitWithFilename(ctx context.Context, ownerID string, token string, destDisk string, destDir string) (string, error) {
	return s.commit(ctx, ownerID, token, destDisk, destDir, true)
}

func (s *DiskUploadStager) commit(ctx context.Context, ownerID, token, destDisk, destDir string, keepName bool) (string, error) {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return "", err
	}

	ext := uploadExtension(claims.Name, claims.MIME)
	name := claims.ID + ext
	if keepName {
		name = path.Join(claims.ID, strings.TrimSuffix(claims.Name, filepath.Ext(claims.Name))+ext)
	}
	destPath := path.Join(strings.Trim(destDir, "/"), name)

	target := s.resolveDisk(ctx, destDisk)
	if err := s.resolveDisk(ctx, "").CopyToDisk(ctx, claims.TempPath, target, destPath); err != nil {
		return "", fmt.Errorf("filago/schema: copy staged upload: %w", err)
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
	return io.NopCloser(bytes.NewReader(data)), s.fileMeta(claims, token), nil
}

// DeleteCommitted deletes a previously committed upload from the target disk.
func (s *DiskUploadStager) DeleteCommitted(ctx context.Context, diskName, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return s.resolveDisk(ctx, diskName).Delete(ctx, path)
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
		if err != nil || !modTime.Before(cutoff) {
			// The form can delete its file at the same time, so a missing file is not a failure.
			continue
		}
		if err := disk.Delete(ctx, filePath); err != nil {
			return deleted, fmt.Errorf("filago/schema: delete temp upload: %w", err)
		}
		deleted++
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
	m := normalizeMIME(mime)
	if len(s.allowedMIMEs) == 0 {
		return isDefaultUploadType(m)
	}
	if _, ok := s.allowedMIMEs[m]; ok {
		return true
	}
	group, _, _ := strings.Cut(m, "/")
	_, ok := s.allowedMIMEs[group+"/*"]
	return ok
}

func (s *DiskUploadStager) signClaims(claims uploadTokenClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	return uploadTokenPrefix + enc + "." + base64.RawURLEncoding.EncodeToString(s.signature(enc)), nil
}

func (s *DiskUploadStager) signature(payload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (s *DiskUploadStager) verifyToken(token, expectedOwnerID string) (uploadTokenClaims, error) {
	var zero uploadTokenClaims
	payload, signature, _ := strings.Cut(strings.TrimPrefix(token, uploadTokenPrefix), ".")
	gotSignature, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(gotSignature, s.signature(payload)) {
		return zero, ErrUploadTokenInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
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
