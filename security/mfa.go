package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrInvalidMFACode indicates an invalid TOTP, email OTP, or recovery code.
	ErrInvalidMFACode = errors.New("filago/security: invalid MFA verification code")
)

// TOTPConfig configures RFC 6238 Time-based One-Time Passwords.
type TOTPConfig struct {
	Issuer string
	Digits int           // 6 or 8 (default 6)
	Period time.Duration // default 30s
	Skew   int           // +/- steps allowed for clock drift (default 1)
}

func (c TOTPConfig) normalized() TOTPConfig {
	if c.Digits != 8 {
		c.Digits = 6
	}
	if c.Period <= 0 {
		c.Period = 30 * time.Second
	}
	if c.Skew == 0 {
		// Match the documented default window of +/- one time step. Callers
		// that need strict verification can pass a negative value (clamped to
		// zero) or compare within the same step themselves.
		c.Skew = 1
	}
	if c.Skew < 0 {
		c.Skew = 0
	}
	return c
}

// GenerateTOTPSecret creates a cryptographically random base32-encoded secret (160-bit).
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("filago/security: generate TOTP secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// TOTPProvisioningURI builds an otpauth://totp/ URI suitable for authenticator QR codes.
func TOTPProvisioningURI(secret, accountName string, cfg TOTPConfig) string {
	cfg = cfg.normalized()
	label := accountName
	if cfg.Issuer != "" {
		label = cfg.Issuer + ":" + accountName
	}

	q := url.Values{}
	q.Set("secret", strings.ToUpper(strings.TrimSpace(secret)))
	if cfg.Issuer != "" {
		q.Set("issuer", cfg.Issuer)
	}
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", cfg.Digits))
	q.Set("period", fmt.Sprintf("%d", int(cfg.Period.Seconds())))

	u := url.URL{
		Scheme: "otpauth",
		Host:   "totp",
		Path:   "/" + label,
		// Authenticator apps read "+" literally, so encode spaces as "%20".
		RawQuery: strings.ReplaceAll(q.Encode(), "+", "%20"),
	}
	return u.String()
}

// GenerateTOTP computes the RFC 6238 TOTP code for secret at time t.
func GenerateTOTP(secret string, t time.Time, cfg TOTPConfig) (string, error) {
	cfg = cfg.normalized()
	counter := uint64(math.Floor(float64(t.Unix()) / cfg.Period.Seconds()))
	return computeHOTP(secret, counter, cfg.Digits)
}

// VerifyTOTP validates code against secret at time t allowing +/- cfg.Skew periods.
func VerifyTOTP(secret, code string, t time.Time, cfg TOTPConfig) bool {
	_, ok := VerifyTOTPStep(secret, code, t, cfg)
	return ok
}

// VerifyTOTPStep validates code against secret at time t allowing +/- cfg.Skew periods
// and returns the matched RFC 6238 counter step so callers can prevent code replay within a window.
func VerifyTOTPStep(secret, code string, t time.Time, cfg TOTPConfig) (int64, bool) {
	cfg = cfg.normalized()
	clean := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(clean) != cfg.Digits {
		return 0, false
	}

	baseCounter := int64(math.Floor(float64(t.Unix()) / cfg.Period.Seconds()))
	for delta := -cfg.Skew; delta <= cfg.Skew; delta++ {
		step := baseCounter + int64(delta)
		if step < 0 {
			continue
		}
		expected, err := computeHOTP(secret, uint64(step), cfg.Digits)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(clean), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func computeHOTP(secret string, counter uint64, digits int) (string, error) {
	cleanSecret := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(cleanSecret)
	if err != nil {
		// Fall back to padded base32 decoding if caller provided '=' padding.
		key, err = base32.StdEncoding.DecodeString(cleanSecret)
		if err != nil {
			return "", fmt.Errorf("filago/security: invalid base32 secret: %w", err)
		}
	}

	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binaryCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	otp := binaryCode % mod
	return fmt.Sprintf("%0*d", digits, otp), nil
}

// GenerateNumericOTP generates a cryptographically random N-digit code (for email OTP).
func GenerateNumericOTP(digits int) (string, error) {
	if digits <= 0 {
		digits = 6
	}
	out := make([]byte, digits)
	for i := 0; i < digits; i++ {
		for {
			var b [1]byte
			if _, err := rand.Read(b[:]); err != nil {
				return "", fmt.Errorf("filago/security: generate numeric OTP: %w", err)
			}
			// Rejection sampling avoids modulo bias (250 is largest multiple of 10 <= 256).
			if b[0] < 250 {
				out[i] = '0' + (b[0] % 10)
				break
			}
		}
	}
	return string(out), nil
}

// GenerateRecoveryCodes generates count human-readable recovery codes (e.g. "ABCD-1234-EF56")
// along with their SHA-256 hex digests for safe database storage.
func GenerateRecoveryCodes(count int) (plaintext []string, hashes []string, err error) {
	if count <= 0 {
		count = 8
	}
	plaintext = make([]string, 0, count)
	hashes = make([]string, 0, count)

	for i := 0; i < count; i++ {
		raw := make([]byte, 6)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, fmt.Errorf("filago/security: generate recovery code: %w", err)
		}
		h := strings.ToUpper(hex.EncodeToString(raw))
		code := fmt.Sprintf("%s-%s-%s", h[0:4], h[4:8], h[8:12])
		plaintext = append(plaintext, code)
		hashes = append(hashes, HashRecoveryCode(code))
	}
	return plaintext, hashes, nil
}

// HashRecoveryCode normalizes and hashes a recovery code using SHA-256.
func HashRecoveryCode(code string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// VerifyRecoveryCode checks code against a slice of stored hashes in constant time
// and returns the matched index (or -1 if none matched) so callers can consume it once.
func VerifyRecoveryCode(code string, storedHashes []string) int {
	candidate := []byte(HashRecoveryCode(code))
	matched := -1
	for i, h := range storedHashes {
		if subtle.ConstantTimeCompare(candidate, []byte(h)) == 1 {
			matched = i
		}
	}
	return matched
}
