// Package security provides HMAC-SHA256 scoped context/action token signing
// and multi-factor authentication (TOTP, email OTP, and recovery codes).
package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrInvalidToken indicates malformed encoding or a failed HMAC check.
	ErrInvalidToken = errors.New("filago/security: invalid or tampered token")
	// ErrExpiredToken indicates the token's ExpiresAt timestamp has passed.
	ErrExpiredToken = errors.New("filago/security: token has expired")
	// ErrScopeMismatch indicates a cross-user, cross-session, or cross-tenant replay attempt.
	ErrScopeMismatch = errors.New("filago/security: token scope mismatch")
	// ErrEmptySecret indicates HMACSigner was initialized with an empty secret key.
	ErrEmptySecret = errors.New("filago/security: signing secret must not be empty")
)

// ContextClaims are HMAC-SHA256 signed and verified on every _schema, _action,
// _table/cell, and _uploads sub-protocol call.
type ContextClaims struct {
	PanelID   string `json:"p"`
	TenantID  string `json:"t,omitempty"`
	UserID    string `json:"u"`
	SessionID string `json:"s"`
	Resource  string `json:"r,omitempty"`
	Page      string `json:"pg,omitempty"`
	RecordKey string `json:"k,omitempty"`
	Operation string `json:"op"`
	ExpiresAt int64  `json:"exp"`
}

// ContextSigner issues and verifies tamper-resistant context and action tokens.
type ContextSigner interface {
	Sign(claims ContextClaims) (string, error)
	Verify(token string, expectedUserID, expectedSessionID, expectedTenantID string) (ContextClaims, error)
}

// HMACSigner implements ContextSigner using HMAC-SHA256 over base64url JSON claims.
// It is immutable after construction and safe for concurrent use.
type HMACSigner struct {
	secret     []byte
	defaultTTL time.Duration
	now        func() time.Time
}

// SignerOption configures optional behavior on HMACSigner.
type SignerOption func(*HMACSigner)

// WithDefaultTTL overrides the default token lifetime (2 hours) used when
// claims.ExpiresAt is zero.
func WithDefaultTTL(ttl time.Duration) SignerOption {
	return func(s *HMACSigner) {
		if ttl > 0 {
			s.defaultTTL = ttl
		}
	}
}

// WithClock overrides the clock used for signing defaults and expiration checks.
func WithClock(now func() time.Time) SignerOption {
	return func(s *HMACSigner) {
		if now != nil {
			s.now = now
		}
	}
}

// NewHMACSigner creates a new HMAC-SHA256 ContextSigner.
// Returns ErrEmptySecret if secret is empty.
func NewHMACSigner(secret []byte, opts ...SignerOption) (*HMACSigner, error) {
	if len(secret) == 0 {
		return nil, ErrEmptySecret
	}
	keyCopy := make([]byte, len(secret))
	copy(keyCopy, secret)

	s := &HMACSigner{
		secret:     keyCopy,
		defaultTTL: 2 * time.Hour,
		now:        time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// MustHMACSigner panics if NewHMACSigner returns an error.
func MustHMACSigner(secret []byte, opts ...SignerOption) *HMACSigner {
	s, err := NewHMACSigner(secret, opts...)
	if err != nil {
		panic(err)
	}
	return s
}

// Sign serializes claims and appends a base64url-encoded HMAC-SHA256 signature.
func (s *HMACSigner) Sign(claims ContextClaims) (string, error) {
	if claims.ExpiresAt == 0 {
		claims.ExpiresAt = s.now().Add(s.defaultTTL).Unix()
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("filago/security: marshal claims: %w", err)
	}

	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.computeMAC(encodedPayload)
	encodedSig := base64.RawURLEncoding.EncodeToString(sig)
	return encodedPayload + "." + encodedSig, nil
}

// Verify checks the HMAC signature, expiration, and scope bindings in constant time.
func (s *HMACSigner) Verify(token string, expectedUserID, expectedSessionID, expectedTenantID string) (ContextClaims, error) {
	var zero ContextClaims

	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return zero, ErrInvalidToken
	}

	gotSig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return zero, ErrInvalidToken
	}

	wantSig := s.computeMAC(parts[0])
	if !hmac.Equal(gotSig, wantSig) {
		return zero, ErrInvalidToken
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return zero, ErrInvalidToken
	}

	var claims ContextClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return zero, ErrInvalidToken
	}

	if claims.ExpiresAt <= s.now().Unix() {
		return zero, ErrExpiredToken
	}

	if claims.UserID != expectedUserID {
		return zero, ErrScopeMismatch
	}
	// Session binding is enforced only when the host supplies a session ID; hosts
	// without session middleware sign and verify against the empty session ID. User
	// and tenant binding always apply regardless.
	if expectedSessionID != "" && claims.SessionID != expectedSessionID {
		return zero, ErrScopeMismatch
	}
	if claims.TenantID != expectedTenantID {
		return zero, ErrScopeMismatch
	}

	return claims, nil
}

func (s *HMACSigner) computeMAC(encodedPayload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}
