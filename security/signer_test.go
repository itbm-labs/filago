package security_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/itbm-labs/filago/security"
)

func TestHMACSignerSignAndVerify(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	signer, err := security.NewHMACSigner(
		[]byte("super-secret-signing-key-32bytes!"),
		security.WithClock(func() time.Time { return now }),
		security.WithDefaultTTL(30*time.Minute),
	)
	if err != nil {
		t.Fatalf("NewHMACSigner: %v", err)
	}

	claims := security.ContextClaims{
		PanelID:   "admin",
		TenantID:  "org_42",
		UserID:    "usr_7",
		SessionID: "sess_abc",
		Resource:  "orders",
		RecordKey: "ord_104",
		Operation: "edit",
	}

	token, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}

	got, err := signer.Verify(token, "usr_7", "sess_abc", "org_42")
	if err != nil {
		t.Fatalf("Verify valid token: %v", err)
	}
	if got.PanelID != "admin" || got.RecordKey != "ord_104" || got.Operation != "edit" {
		t.Fatalf("unexpected claims: %+v", got)
	}

	// Cross-user replay must fail.
	if _, err := signer.Verify(token, "usr_999", "sess_abc", "org_42"); !errors.Is(err, security.ErrScopeMismatch) {
		t.Fatalf("expected ErrScopeMismatch for wrong user, got %v", err)
	}

	// Cross-session replay must fail.
	if _, err := signer.Verify(token, "usr_7", "sess_other", "org_42"); !errors.Is(err, security.ErrScopeMismatch) {
		t.Fatalf("expected ErrScopeMismatch for wrong session, got %v", err)
	}

	// Cross-tenant replay must fail.
	if _, err := signer.Verify(token, "usr_7", "sess_abc", "org_99"); !errors.Is(err, security.ErrScopeMismatch) {
		t.Fatalf("expected ErrScopeMismatch for wrong tenant, got %v", err)
	}

	// Tampered token must fail.
	tampered := token[:len(token)-2] + "AA"
	if _, err := signer.Verify(tampered, "usr_7", "sess_abc", "org_42"); !errors.Is(err, security.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for tampered token, got %v", err)
	}

	// Expired token must fail.
	expiredSigner := security.MustHMACSigner(
		[]byte("super-secret-signing-key-32bytes!"),
		security.WithClock(func() time.Time { return now.Add(31 * time.Minute) }),
	)
	if _, err := expiredSigner.Verify(token, "usr_7", "sess_abc", "org_42"); !errors.Is(err, security.ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestHMACSignerEmptySecret(t *testing.T) {
	t.Parallel()
	if _, err := security.NewHMACSigner(nil); !errors.Is(err, security.ErrEmptySecret) {
		t.Fatalf("expected ErrEmptySecret, got %v", err)
	}
}

func TestHMACSignerConcurrency(t *testing.T) {
	t.Parallel()
	signer := security.MustHMACSigner([]byte("concurrent-secret-key"))

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := signer.Sign(security.ContextClaims{
				PanelID:   "admin",
				UserID:    "usr_1",
				SessionID: "sess_1",
				TenantID:  "ten_1",
				Operation: "table",
			})
			if err != nil {
				t.Errorf("Sign: %v", err)
				return
			}
			if _, err := signer.Verify(tok, "usr_1", "sess_1", "ten_1"); err != nil {
				t.Errorf("Verify: %v", err)
			}
		}()
	}
	wg.Wait()
}
