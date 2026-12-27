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
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidMFACode indicates an invalid TOTP, email OTP, or recovery code.
var ErrInvalidMFACode = errors.New("filago/security: invalid MFA verification code")

// secretEncoding is the format that authenticator apps use for a TOTP secret.
var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// TOTPConfig configures RFC 6238 Time-based One-Time Passwords.
type TOTPConfig struct {
	Issuer string
	Digits int           // 6 or 8 (default 6)
	Period time.Duration // default 30s
	Skew   int           // +/- steps allowed for clock drift (default 1, a negative value for none)
}

func (c TOTPConfig) normalized() TOTPConfig {
	if c.Digits != 8 {
		c.Digits = 6
	}
	if c.Period <= 0 {
		c.Period = 30 * time.Second
	}
	if c.Skew == 0 {
		c.Skew = 1
	}
	c.Skew = max(c.Skew, 0)
	return c
}

// GenerateTOTPSecret creates a cryptographically random base32-encoded secret (160-bit).
func GenerateTOTPSecret() string { return secretEncoding.EncodeToString(randomBytes(20)) }

func randomBytes(n int) []byte {
	raw := make([]byte, n)
	_, _ = rand.Read(raw) // It never returns an error.
	return raw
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
	q.Set("digits", strconv.Itoa(cfg.Digits))
	q.Set("period", strconv.Itoa(int(cfg.Period.Seconds())))

	u := url.URL{
		Scheme: "otpauth",
		Host:   "totp",
		Path:   "/" + label,
		// Authenticator apps read "+" literally, so encode spaces as "%20".
		RawQuery: strings.ReplaceAll(q.Encode(), "+", "%20"),
	}
	return u.String()
}

// step returns the RFC 6238 counter for time t.
func (c TOTPConfig) step(t time.Time) int64 {
	return int64(math.Floor(float64(t.Unix()) / c.Period.Seconds()))
}

// GenerateTOTP computes the RFC 6238 TOTP code for secret at time t.
func GenerateTOTP(secret string, t time.Time, cfg TOTPConfig) (string, error) {
	cfg = cfg.normalized()
	return computeHOTP(secret, uint64(cfg.step(t)), cfg.Digits)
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

	now, skew := cfg.step(t), int64(cfg.Skew)
	for step := max(0, now-skew); step <= now+skew; step++ {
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
	key, err := secretEncoding.DecodeString(strings.TrimRight(cleanSecret, "="))
	if err != nil {
		return "", fmt.Errorf("filago/security: invalid base32 secret: %w", err)
	}

	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	otp := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, otp%uint32(math.Pow10(digits))), nil
}

// GenerateNumericOTP generates a cryptographically random N-digit code (for email OTP).
func GenerateNumericOTP(digits int) string {
	if digits <= 0 {
		digits = 6
	}
	out := make([]byte, 0, digits)
	for len(out) < digits {
		// Only the bytes below 250 give each digit the same chance.
		if b := randomBytes(1)[0]; b < 250 {
			out = append(out, '0'+b%10)
		}
	}
	return string(out)
}

const (
	recoveryCodeBytes  = 10
	recoveryCodeGroup  = 4
	defaultRecoverySet = 8
)

// GenerateRecoveryCodes generates count recovery codes of 80 random bits, such as
// "ABCD-1234-EF56-7890-CDEF", with their SHA-256 hex digests for the database.
func GenerateRecoveryCodes(count int) (plaintext, hashes []string) {
	if count <= 0 {
		count = defaultRecoverySet
	}
	for range count {
		digits := strings.ToUpper(hex.EncodeToString(randomBytes(recoveryCodeBytes)))
		var groups []string
		for group := range slices.Chunk([]byte(digits), recoveryCodeGroup) {
			groups = append(groups, string(group))
		}
		code := strings.Join(groups, "-")
		plaintext = append(plaintext, code)
		hashes = append(hashes, HashRecoveryCode(code))
	}
	return plaintext, hashes
}

// HashRecoveryCode returns the SHA-256 hex digest of a recovery code. The case, the spaces,
// and the dashes in the code do not matter.
func HashRecoveryCode(code string) string {
	normalized := strings.NewReplacer("-", "", " ", "").Replace(strings.ToUpper(strings.TrimSpace(code)))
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
