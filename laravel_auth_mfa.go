package filago

import (
	"cmp"
	"context"
	"crypto/subtle"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/security"
)

type emailOTPEntry struct {
	Hash      string    `json:"hash"`
	ExpiresAt time.Time `json:"expires_at"`
}

// usedCodeTTL is how long a used code is remembered. A TOTP code is valid for less than
// two minutes, also with clock skew.
const usedCodeTTL = 10 * time.Minute

func (a *LaravelAuthProvider[U]) hasMFAStore() bool { return a.cfg.MFAStore != nil }

func (a *LaravelAuthProvider[U]) MFAStatus(ctx context.Context, user PanelUser) (MFAStatus, error) {
	if !a.hasMFAStore() {
		return MFAStatus{}, ErrMFAStoreRequired
	}
	rec, err := a.cfg.MFAStore.LoadMFA(ctx, user.FilagoID())
	if err != nil {
		return MFAStatus{}, err
	}
	var methods []string
	if rec.Enabled && rec.TOTPSecret != "" {
		methods = append(methods, "totp")
	}
	if len(rec.RecoveryCodeHashes) > 0 {
		methods = append(methods, "recovery_code")
	}
	if a.cfg.SendEmailOTP != nil {
		methods = append(methods, "email_otp")
	}
	return MFAStatus{
		Enabled:            rec.Enabled,
		Required:           rec.Required || a.cfg.RequireMFA,
		Methods:            methods,
		RecoveryCodesCount: len(rec.RecoveryCodeHashes),
		EmailVerified:      a.IsEmailVerified(ctx, user),
	}, nil
}

func (a *LaravelAuthProvider[U]) SetupTOTP(_ *web.Request, user PanelUser) (TOTPSetup, error) {
	secret := security.GenerateTOTPSecret()
	account := cmp.Or(emailOf(user), user.FilagoName(), user.FilagoID())
	uri := security.TOTPProvisioningURI(secret, account, security.TOTPConfig{
		Issuer: a.cfg.TOTPIssuer,
	})
	return TOTPSetup{Secret: secret, ProvisioningURI: uri}, nil
}

func (a *LaravelAuthProvider[U]) EnableTOTP(r *web.Request, user PanelUser, secret, code string) ([]string, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, ErrInvalidMFACode
	}
	step, ok := security.VerifyTOTPStep(secret, code, a.now(), security.TOTPConfig{Issuer: a.cfg.TOTPIssuer})
	if !ok {
		return nil, ErrInvalidMFACode
	}
	plain, hashes := security.GenerateRecoveryCodes(8)
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	rec, err := a.cfg.MFAStore.LoadMFA(r.Context(), user.FilagoID())
	if err != nil {
		return nil, err
	}
	rec.TOTPSecret, rec.Enabled, rec.RecoveryCodeHashes = secret, true, hashes
	if err := a.cfg.MFAStore.SaveMFA(r.Context(), user.FilagoID(), rec); err != nil {
		return nil, err
	}
	a.useTOTPStepLocked(r.Context(), user.FilagoID(), step)
	return plain, nil
}

// useTOTPStepLocked records that the user signed in with the code of step. It reports false
// when that code, or a later one, was already used.
func (a *LaravelAuthProvider[U]) useTOTPStepLocked(ctx context.Context, userID string, step int64) bool {
	if last, seen := a.usedTOTPStep[userID]; seen && step <= last {
		return false
	}
	a.usedTOTPStep[userID] = step
	return a.useOnce(ctx, fmt.Sprintf("totp:%s:%d", userID, step))
}

// useOnce reports whether no server used code before. Without a cache it reports true, and
// only the state of this process prevents a second use.
func (a *LaravelAuthProvider[U]) useOnce(ctx context.Context, code string) (first bool) {
	first = true
	withCache(func() {
		if added, err := cache.Add(ctx, a.cacheKey("used:"+code), true, usedCodeTTL); err == nil {
			first = added
		}
	})
	return first
}

func (a *LaravelAuthProvider[U]) cacheKey(name string) string {
	return fmt.Sprintf("filago:mfa:%s:%s", reflect.TypeFor[U](), name)
}

// withCache runs fn, which uses the cache of the application. The cache package panics when
// the context has no application, and fn then has no effect.
func withCache(fn func()) {
	defer func() { _ = recover() }()
	fn()
}

func (a *LaravelAuthProvider[U]) DisableMFA(r *web.Request, user PanelUser, password string) error {
	if strings.TrimSpace(password) == "" || !a.CheckPassword(r, user, password) {
		return ErrInvalidCredentials
	}
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	userID := user.FilagoID()
	rec, err := a.cfg.MFAStore.LoadMFA(r.Context(), userID)
	if err != nil {
		return err
	}
	delete(a.usedTOTPStep, userID)
	a.forgetEmailOTPLocked(r.Context(), userID)
	if rec.Required {
		// The user must enroll again, so the requirement stays in the store.
		return a.cfg.MFAStore.SaveMFA(r.Context(), userID, MFARecord{Required: true})
	}
	return a.cfg.MFAStore.DeleteMFA(r.Context(), userID)
}

func (a *LaravelAuthProvider[U]) SendEmailOTP(r *web.Request, user PanelUser) error {
	if a.cfg.SendEmailOTP == nil {
		return ErrAuthNotSupported
	}
	code := security.GenerateNumericOTP(6)
	userID := user.FilagoID()
	a.mfaMu.Lock()
	a.storeEmailOTPLocked(r.Context(), userID, emailOTPEntry{
		Hash:      security.HashRecoveryCode(code),
		ExpiresAt: a.now().Add(a.cfg.EmailOTPTTL),
	})
	a.mfaMu.Unlock()

	if err := a.cfg.SendEmailOTP(r.Context(), user, code); err != nil {
		a.mfaMu.Lock()
		a.forgetEmailOTPLocked(r.Context(), userID)
		a.mfaMu.Unlock()
		return err
	}
	return nil
}

func (a *LaravelAuthProvider[U]) storeEmailOTPLocked(ctx context.Context, userID string, entry emailOTPEntry) {
	delete(a.emailOTPs, userID)
	stored := false
	withCache(func() {
		stored = cache.Put(ctx, a.cacheKey("email:"+userID), entry, a.cfg.EmailOTPTTL) == nil
	})
	if !stored {
		a.emailOTPs[userID] = entry
	}
}

func (a *LaravelAuthProvider[U]) loadEmailOTPLocked(ctx context.Context, userID string) (entry emailOTPEntry, ok bool) {
	if entry, ok = a.emailOTPs[userID]; ok {
		return entry, true
	}
	withCache(func() {
		found, hit, err := cache.Get[emailOTPEntry](ctx, a.cacheKey("email:"+userID))
		if err == nil && hit {
			entry, ok = found, true
		}
	})
	return entry, ok
}

func (a *LaravelAuthProvider[U]) forgetEmailOTPLocked(ctx context.Context, userID string) {
	delete(a.emailOTPs, userID)
	withCache(func() { _ = cache.Forget(ctx, a.cacheKey("email:"+userID)) })
}

func (a *LaravelAuthProvider[U]) VerifyEmailOTP(r *web.Request, user PanelUser, code string) error {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	return a.verifyEmailOTPLocked(r.Context(), user.FilagoID(), code)
}

func (a *LaravelAuthProvider[U]) verifyEmailOTPLocked(ctx context.Context, userID, code string) error {
	entry, ok := a.loadEmailOTPLocked(ctx, userID)
	if !ok {
		return ErrInvalidMFACode
	}
	if a.now().After(entry.ExpiresAt) {
		a.forgetEmailOTPLocked(ctx, userID)
		return ErrInvalidMFACode
	}
	candidate := security.HashRecoveryCode(code)
	if subtle.ConstantTimeCompare([]byte(candidate), []byte(entry.Hash)) != 1 {
		return ErrInvalidMFACode
	}
	a.forgetEmailOTPLocked(ctx, userID)
	if !a.useOnce(ctx, "email:"+userID+":"+entry.Hash+entry.ExpiresAt.UTC().Format(time.RFC3339Nano)) {
		return ErrInvalidMFACode
	}
	return nil
}

func (a *LaravelAuthProvider[U]) VerifyMFA(r *web.Request, user PanelUser, code string) error {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()

	userID := user.FilagoID()
	rec, err := a.cfg.MFAStore.LoadMFA(r.Context(), userID)
	if err != nil {
		return err
	}
	if rec.Enabled && rec.TOTPSecret != "" {
		if step, ok := security.VerifyTOTPStep(rec.TOTPSecret, code, a.now(), security.TOTPConfig{Issuer: a.cfg.TOTPIssuer}); ok {
			if !a.useTOTPStepLocked(r.Context(), userID, step) {
				return ErrInvalidMFACode
			}
			return nil
		}
		if idx := security.VerifyRecoveryCode(code, rec.RecoveryCodeHashes); idx >= 0 {
			if !a.useOnce(r.Context(), "recovery:"+userID+":"+rec.RecoveryCodeHashes[idx]) {
				return ErrInvalidMFACode
			}
			rec.RecoveryCodeHashes = slices.Delete(slices.Clone(rec.RecoveryCodeHashes), idx, idx+1)
			return a.cfg.MFAStore.SaveMFA(r.Context(), userID, rec)
		}
	}
	if a.cfg.SendEmailOTP != nil {
		return a.verifyEmailOTPLocked(r.Context(), userID, code)
	}
	return ErrInvalidMFACode
}

func (a *LaravelAuthProvider[U]) RegenerateRecoveryCodes(r *web.Request, user PanelUser) ([]string, error) {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	rec, err := a.cfg.MFAStore.LoadMFA(r.Context(), user.FilagoID())
	if err != nil {
		return nil, err
	}
	if !rec.Enabled {
		return nil, ErrMFANotEnabled
	}
	plain, hashes := security.GenerateRecoveryCodes(8)
	rec.RecoveryCodeHashes = hashes
	if err := a.cfg.MFAStore.SaveMFA(r.Context(), user.FilagoID(), rec); err != nil {
		return nil, err
	}
	return plain, nil
}
