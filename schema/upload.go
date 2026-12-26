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
	"maps"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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

// UploadInspector is optionally implemented by TempUploadStager to verify owner/expiry
// and return signed FileMeta for per-field AcceptedFileTypes and MaxSizeKB validation.
type UploadInspector interface {
	Inspect(ownerID string, token string) (wire.FileMeta, error)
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
// Actual file content bytes are sniffed with http.DetectContentType so spoofed or
// executable uploads cannot bypass MIME validation.
func (s *DiskUploadStager) Stage(ctx context.Context, ownerID string, filename string, mime string, r io.Reader) (string, wire.FileMeta, error) {
	safeName := sanitizeFilename(filename)

	limited := io.LimitReader(r, s.maxBytes+1)
	buf, err := io.ReadAll(limited)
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
		MIME:      verifiedMIME,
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
		MIME:      verifiedMIME,
	}
	if s.previewBaseURL != "" {
		meta.PreviewURL = s.previewBaseURL + "/" + token
	}
	return token, meta, nil
}

// Inspect verifies token signature, expiration, and ownerID, returning the verified FileMeta.
func (s *DiskUploadStager) Inspect(ownerID string, token string) (wire.FileMeta, error) {
	claims, err := s.verifyToken(token, ownerID)
	if err != nil {
		return wire.FileMeta{}, err
	}
	meta := wire.FileMeta{
		Name:      claims.Name,
		SizeBytes: claims.SizeBytes,
		MIME:      claims.MIME,
	}
	if s.previewBaseURL != "" {
		meta.PreviewURL = s.previewBaseURL + "/" + token
	}
	return meta, nil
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
	m := normalizeMIME(mime)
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

func normalizeMIME(mime string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
}

func mimeMatchesList(mime string, filename string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	m := normalizeMIME(mime)
	ext := strings.ToLower(filepath.Ext(filename))
	for _, entry := range allowed {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if rule == m {
			return true
		}
		if strings.HasSuffix(rule, "/*") {
			prefix := strings.TrimSuffix(rule, "*")
			if strings.HasPrefix(m, prefix) {
				return true
			}
		}
		if strings.HasPrefix(rule, ".") && ext != "" && rule == ext {
			return true
		}
	}
	return false
}

func resolveVerifiedMIME(filename, declaredRaw string, buf []byte) (string, error) {
	declared := normalizeMIME(declaredRaw)
	if hasExecutableMagic(buf) {
		return "", ErrUploadDisallowedMIME
	}
	if len(buf) == 0 {
		if declared == "" {
			return "application/octet-stream", nil
		}
		return declared, nil
	}

	sniffed := normalizeMIME(http.DetectContentType(buf))
	ext := strings.ToLower(filepath.Ext(filename))

	if declared == "" || declared == "application/octet-stream" {
		if sniffed == "text/plain" {
			switch ext {
			case ".csv":
				return "text/csv", nil
			case ".json":
				if json.Valid(buf) {
					return "application/json", nil
				}
			}
		}
		return sniffed, nil
	}

	canonicalDeclared := declared
	if canonicalDeclared == "image/jpg" {
		canonicalDeclared = "image/jpeg"
	}
	if sniffed == canonicalDeclared {
		return canonicalDeclared, nil
	}

	switch sniffed {
	case "text/plain":
		switch canonicalDeclared {
		case "text/csv", "text/tab-separated-values", "text/markdown", "text/calendar", "text/css":
			return canonicalDeclared, nil
		case "application/vnd.ms-excel":
			if ext == ".csv" {
				return "text/csv", nil
			}
		case "application/json":
			if json.Valid(buf) {
				return "application/json", nil
			}
			return "", ErrUploadDisallowedMIME
		}
	case "application/zip":
		if canonicalDeclared == "application/x-zip-compressed" ||
			strings.HasPrefix(canonicalDeclared, "application/vnd.openxmlformats-officedocument.") ||
			strings.HasPrefix(canonicalDeclared, "application/vnd.oasis.opendocument.") {
			return canonicalDeclared, nil
		}
	case "text/xml":
		if canonicalDeclared == "application/xml" || canonicalDeclared == "image/svg+xml" {
			return canonicalDeclared, nil
		}
	}

	return "", ErrUploadDisallowedMIME
}

func hasExecutableMagic(buf []byte) bool {
	if len(buf) < 2 {
		return false
	}
	// ELF binary
	if bytes.HasPrefix(buf, []byte{0x7f, 'E', 'L', 'F'}) {
		return true
	}
	// Mach-O / Universal binary
	if len(buf) >= 4 {
		switch {
		case bytes.HasPrefix(buf, []byte{0xfe, 0xed, 0xfa, 0xce}),
			bytes.HasPrefix(buf, []byte{0xce, 0xfa, 0xed, 0xfe}),
			bytes.HasPrefix(buf, []byte{0xfe, 0xed, 0xfa, 0xcf}),
			bytes.HasPrefix(buf, []byte{0xcf, 0xfa, 0xed, 0xfe}),
			bytes.HasPrefix(buf, []byte{0xca, 0xfe, 0xba, 0xbe}):
			return true
		}
	}
	// PE/DOS executable (MZ followed by non-text/control bytes such as MZ\x90\x00)
	if buf[0] == 'M' && buf[1] == 'Z' && len(buf) >= 4 {
		limit := len(buf)
		if limit > 64 {
			limit = 64
		}
		for _, b := range buf[2:limit] {
			if b == 0x00 || b == 0x90 {
				return true
			}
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

// uploadUserError is an upload failure whose text is safe to show to the user.
type uploadUserError string

func (e uploadUserError) Error() string { return string(e) }

// uploadErrorMessage returns the validation message for an upload failure without
// exposing internal error text.
func uploadErrorMessage(err error) string {
	var userErr uploadUserError
	switch {
	case errors.As(err, &userErr):
		return userErr.Error()
	case errors.Is(err, ErrUploadTokenInvalid), errors.Is(err, ErrUploadOwnerMismatch):
		return "Invalid or unauthorized file reference."
	case errors.Is(err, ErrUploadExpired):
		return "This upload has expired. Upload the file again."
	case errors.Is(err, ErrUploadTooLarge):
		return "The file is too large."
	case errors.Is(err, ErrUploadDisallowedMIME):
		return "This file type is not allowed."
	default:
		return "The file could not be saved. Try again."
	}
}

// CommittedUpload identifies a file newly promoted from temporary staging to final storage
// so callers can roll back (delete) orphaned files if a subsequent DB transaction fails.
type CommittedUpload struct {
	Disk string
	Path string
}

// CommittedUploadCleaner is optionally implemented by TempUploadStager (including DiskUploadStager)
// to delete committed files when a database transaction rolls back.
type CommittedUploadCleaner interface {
	DeleteCommitted(ctx context.Context, diskName, path string) error
}

// DeleteCommitted deletes a previously committed upload from the target disk.
func (s *DiskUploadStager) DeleteCommitted(ctx context.Context, diskName, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	disk := s.resolveDisk(ctx, diskName)
	if disk == nil {
		return nil
	}
	return disk.Delete(ctx, path)
}

// CleanupCommittedUploads deletes all newly committed uploads best-effort (used on DB tx rollback).
func CleanupCommittedUploads(ctx context.Context, stager TempUploadStager, committed []CommittedUpload) {
	if len(committed) == 0 || stager == nil {
		return
	}
	cleaner, ok := stager.(CommittedUploadCleaner)
	if !ok {
		return
	}
	for _, item := range committed {
		_ = cleaner.DeleteCommitted(ctx, item.Disk, item.Path)
	}
}

// CommitUploads recursively walks bp.Nodes() (including nested sections, relationship
// prefixes, repeaters, and builder blocks), validates per-field upload constraints via
// UploadInspector when available, promotes every staged FileUpload token to its final
// destination, rejects unverified/arbitrary file paths, and replaces tokens with committed paths.
func CommitUploads(ctx context.Context, bp *Blueprint, stager TempUploadStager, ownerID string, state map[string]any) map[string][]string {
	_, errs := CommitUploadsWithExisting(ctx, bp, stager, ownerID, state, nil)
	return errs
}

// CommitUploadsWithExisting behaves like CommitUploads while additionally allowing non-staged
// file paths that already existed at the corresponding field in existingState (for record updates).
// Any arbitrary path string (such as "../.env" or another tenant's path) not present in
// existingState is rejected with a validation error.
func CommitUploadsWithExisting(
	ctx context.Context,
	bp *Blueprint,
	stager TempUploadStager,
	ownerID string,
	state map[string]any,
	existingState map[string]any,
) ([]CommittedUpload, map[string][]string) {
	errs := make(map[string][]string)
	if bp == nil || state == nil {
		return nil, errs
	}
	rootEC := &EvalContext{
		Ctx:          ctx,
		UserID:       ownerID,
		State:        state,
		UploadStager: stager,
	}
	var existingEC *EvalContext
	if existingState != nil {
		existingEC = &EvalContext{
			Ctx:   ctx,
			State: existingState,
		}
	}
	var committed []CommittedUpload
	commitUploadsWalk(ctx, bp.Nodes(), rootEC, rootEC, existingEC, stager, ownerID, "", "", errs, &committed)
	if len(errs) > 0 && len(committed) > 0 {
		CleanupCommittedUploads(ctx, stager, committed)
		committed = nil
	}
	return committed, errs
}

// uploadPaths returns the trimmed file references held by an upload field value,
// which is a single string or a list of strings. The result is false for any other
// type of value.
func uploadPaths(value any) ([]string, bool) {
	switch v := value.(type) {
	case nil:
		return nil, true
	case string:
		return []string{strings.TrimSpace(v)}, true
	case []string:
		paths := make([]string, len(v))
		for i, s := range v {
			paths[i] = strings.TrimSpace(s)
		}
		return paths, true
	case []any:
		paths := make([]string, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			paths[i] = strings.TrimSpace(s)
		}
		return paths, true
	default:
		return nil, false
	}
}

func collectExistingPaths(existingEC *EvalContext, localPath, fullPath string) map[string]struct{} {
	out := make(map[string]struct{})
	if existingEC == nil || existingEC.State == nil {
		return out
	}
	addVal := func(v any) {
		paths, _ := uploadPaths(v)
		for _, p := range paths {
			if p != "" {
				out[p] = struct{}{}
			}
		}
	}
	if localPath != "" {
		addVal(existingEC.Get(localPath))
	}
	if fullPath != "" && fullPath != localPath {
		addVal(existingEC.Get(fullPath))
	}
	return out
}

func commitUploadsWalk(
	ctx context.Context,
	nodes []Node,
	currEC *EvalContext,
	rootEC *EvalContext,
	existingEC *EvalContext,
	stager TempUploadStager,
	ownerID string,
	itemPrefix string,
	relPrefix string,
	errs map[string][]string,
	committed *[]CommittedUpload,
) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if l, ok := n.(*LayoutNode); ok {
			childRel := relPrefix
			if l.relationship != "" {
				childRel = prefixPathIfNeeded(relPrefix, l.relationship)
			}
			if len(l.children) > 0 {
				commitUploadsWalk(ctx, l.children, currEC, rootEC, existingEC, stager, ownerID, itemPrefix, childRel, errs, committed)
			}
			continue
		}

		f, ok := n.(*Field)
		if !ok {
			if children := n.Children(); len(children) > 0 {
				commitUploadsWalk(ctx, children, currEC, rootEC, existingEC, stager, ownerID, itemPrefix, relPrefix, errs, committed)
			}
			continue
		}

		localPath := prefixPathIfNeeded(relPrefix, f.Path())
		fullPath := joinStatePath(itemPrefix, localPath)

		if f.isItemContainer() {
			if localPath == "" {
				continue
			}
			containerVal := currEC.Get(localPath)
			if containerVal == nil {
				continue
			}
			var existingContainer any
			if existingEC != nil {
				existingContainer = existingEC.Get(localPath)
			}
			forEachCommitItem(containerVal, func(key string, itemMap map[string]any) {
				var existingItemEC *EvalContext
				if existingItemMap := findCommitItemByKey(existingContainer, key); existingItemMap != nil {
					if f.kind == "builder" {
						if dataMap, ok := existingItemMap["data"].(map[string]any); ok {
							existingItemEC = &EvalContext{Ctx: ctx, State: dataMap}
						} else {
							existingItemEC = &EvalContext{Ctx: ctx, State: existingItemMap}
						}
					} else {
						existingItemEC = &EvalContext{Ctx: ctx, State: existingItemMap}
					}
				}
				if f.kind == "builder" {
					blockType, _ := itemMap["type"].(string)
					block, exists := f.blocksByType[blockType]
					if !exists {
						return
					}
					itemState, childItemPrefix := builderItemStateAndPrefix(fullPath, key, itemMap)
					itemEC := currEC.itemContext(itemState, localPath)
					commitUploadsWalk(ctx, block.Children, itemEC, rootEC, existingItemEC, stager, ownerID, childItemPrefix, "", errs, committed)
					return
				}
				itemEC := currEC.itemContext(itemMap, localPath)
				childItemPrefix := fullPath + "." + key
				commitUploadsWalk(ctx, f.children, itemEC, rootEC, existingItemEC, stager, ownerID, childItemPrefix, "", errs, committed)
			})
			continue
		}

		if disk, directory, isUpload := f.UploadTarget(); isUpload && localPath != "" {
			raw := currEC.Get(localPath)
			if raw == nil {
				continue
			}
			allowedExisting := collectExistingPaths(existingEC, localPath, fullPath)
			var inspector UploadInspector
			var hasInspector bool
			if stager != nil {
				inspector, hasInspector = stager.(UploadInspector)
			}
			commitOne := func(token string) (string, error) {
				if token == "" {
					return "", nil
				}
				if !strings.HasPrefix(token, "up_") {
					if _, ok := allowedExisting[token]; ok {
						return token, nil
					}
					return "", uploadUserError("Invalid or unauthorized file reference.")
				}
				if stager == nil {
					return "", uploadUserError("Upload staging is not configured.")
				}
				if hasInspector {
					meta, err := inspector.Inspect(ownerID, token)
					if err != nil {
						return "", err
					}
					if err := f.validateUploadMeta(meta); err != nil {
						return "", err
					}
				}
				finalPath, err := stager.Commit(ctx, ownerID, token, disk, directory)
				if err != nil {
					return "", err
				}
				*committed = append(*committed, CommittedUpload{Disk: disk, Path: finalPath})
				return finalPath, nil
			}

			writeFinal := func(final any) {
				currEC.Set(localPath, final)
				if fullPath != localPath && rootEC != nil && rootEC.State != nil {
					if _, flatExists := rootEC.State[fullPath]; flatExists {
						rootEC.State[fullPath] = final
					}
				}
			}

			tokens, ok := uploadPaths(raw)
			if !ok {
				errs[fullPath] = append(errs[fullPath], "Invalid file upload value.")
				continue
			}
			final := make([]string, 0, len(tokens))
			failed := false
			for _, token := range tokens {
				finalPath, err := commitOne(token)
				if err != nil {
					errs[fullPath] = append(errs[fullPath], uploadErrorMessage(err))
					failed = true
					break
				}
				if finalPath != "" {
					final = append(final, finalPath)
				}
			}
			if failed || len(tokens) == 0 {
				continue
			}
			if _, single := raw.(string); !single {
				writeFinal(final)
			} else if len(final) == 1 {
				writeFinal(final[0])
			}
			continue
		}

		if len(f.children) > 0 {
			commitUploadsWalk(ctx, f.children, currEC, rootEC, existingEC, stager, ownerID, itemPrefix, relPrefix, errs, committed)
		}
	}
}

func findCommitItemByKey(container any, key string) map[string]any {
	if container == nil {
		return nil
	}
	switch items := container.(type) {
	case map[string]any:
		if m, ok := items[key].(map[string]any); ok {
			return m
		}
	case []any:
		if idx, err := strconv.Atoi(key); err == nil && idx >= 0 && idx < len(items) {
			if m, ok := items[idx].(map[string]any); ok {
				return m
			}
		}
	case []map[string]any:
		if idx, err := strconv.Atoi(key); err == nil && idx >= 0 && idx < len(items) {
			return items[idx]
		}
	}
	return nil
}

func forEachCommitItem(container any, fn func(key string, item map[string]any)) {
	switch items := container.(type) {
	case map[string]any:
		keys := slices.Sorted(maps.Keys(items))
		for _, k := range keys {
			if m, ok := items[k].(map[string]any); ok && m != nil {
				fn(k, m)
			}
		}
	case []any:
		for i, raw := range items {
			if m, ok := raw.(map[string]any); ok && m != nil {
				fn(strconv.Itoa(i), m)
			}
		}
	case []map[string]any:
		for i, m := range items {
			if m != nil {
				fn(strconv.Itoa(i), m)
			}
		}
	}
}
