package security_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/itbm-labs/filago/security"
)

func TestTOTPRFC6238AndSkew(t *testing.T) {
	t.Parallel()

	// RFC 6238 SHA-1 test secret "12345678901234567890" base32-encoded:
	const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	ts := time.Unix(59, 0).UTC()

	code, err := security.GenerateTOTP(rfcSecret, ts, security.TOTPConfig{
		Digits: 8,
		Period: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	if code != "94287082" {
		t.Fatalf("RFC 6238 vector mismatch: want 94287082, got %s", code)
	}

	// Verify 6-digit flow with clock skew tolerance (+/- 1 step = 30s).
	secret := security.GenerateTOTPSecret()

	cfg := security.TOTPConfig{Issuer: "Acme Ops", Digits: 6, Period: 30 * time.Second, Skew: 1}
	uri := security.TOTPProvisioningURI(secret, "alex@acme.test", cfg)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected provisioning URI: %s", uri)
	}

	if !strings.Contains(uri, "issuer=Acme%20Ops") {
		t.Fatalf("expected spaces in the issuer to be percent-encoded: %s", uri)
	}

	now := time.Date(2026, 12, 4, 15, 0, 15, 0, time.UTC)
	validCode, err := security.GenerateTOTP(secret, now, cfg)
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}

	if !security.VerifyTOTP(secret, validCode, now, cfg) {
		t.Fatalf("expected valid code to verify at current time")
	}
	if !security.VerifyTOTP(secret, validCode, now.Add(30*time.Second), cfg) {
		t.Fatalf("expected valid code to verify within +1 skew window")
	}
	if security.VerifyTOTP(secret, validCode, now.Add(90*time.Second), cfg) {
		t.Fatalf("expected code outside skew window to be rejected")
	}
}

func TestEmailOTPAndRecoveryCodes(t *testing.T) {
	t.Parallel()

	otp := security.GenerateNumericOTP(6)
	if len(otp) != 6 {
		t.Fatalf("expected 6-digit OTP, got %q", otp)
	}

	codes, hashes := security.GenerateRecoveryCodes(8)
	if len(codes) != 8 || len(hashes) != 8 {
		t.Fatalf("expected 8 codes and 8 hashes")
	}

	idx := security.VerifyRecoveryCode(strings.ToLower(codes[3]), hashes)
	if idx != 3 {
		t.Fatalf("expected recovery code index 3, got %d", idx)
	}
	if bad := security.VerifyRecoveryCode("0000-0000-0000", hashes); bad != -1 {
		t.Fatalf("expected invalid recovery code to return -1, got %d", bad)
	}
}

// A scanner reads the size of the code from its timing patterns, the row and the column of
// alternating modules between the finder patterns.
func TestQRCodeTimingPatterns(t *testing.T) {
	t.Parallel()

	for _, length := range []int{1, 60, 200, 367} {
		matrix, err := security.GenerateQRCodeMatrix(strings.Repeat("a", length))
		if err != nil {
			t.Fatal(err)
		}
		for i := 8; i < len(matrix)-8; i++ {
			if dark := i%2 == 0; matrix[6][i] != dark || matrix[i][6] != dark {
				t.Errorf("code for %d bytes: timing module %d is wrong", length, i)
			}
		}
	}
	if _, err := security.GenerateQRCodeMatrix(strings.Repeat("a", 368)); !errors.Is(err, security.ErrQRContentTooLong) {
		t.Errorf("error for 368 bytes = %v", err)
	}
}
