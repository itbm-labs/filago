package filago

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

var (
	// ErrAuthNotSupported indicates the configured AuthProvider does not implement a specific auth operation.
	ErrAuthNotSupported = errors.New("filago: auth operation not supported")
	// ErrInvalidCredentials indicates an invalid email/password combination.
	ErrInvalidCredentials = errors.New("These credentials do not match our records.")
	// ErrInvalidResetToken indicates a password reset token is invalid or expired.
	ErrInvalidResetToken = errors.New("This password reset token is invalid or expired.")
	// ErrInvalidVerification indicates an email verification link is invalid or expired.
	ErrInvalidVerification = errors.New("This verification link is invalid or expired.")
	// ErrEmailNotVerified indicates the user must verify their email address before accessing the panel.
	ErrEmailNotVerified = errors.New("Your email address is not verified.")
	// ErrMFARequired indicates the user must complete multi-factor authentication.
	ErrMFARequired = errors.New("Multi-factor authentication verification is required.")
	// ErrInvalidMFACode indicates an invalid TOTP, email OTP, or recovery code.
	ErrInvalidMFACode = security.ErrInvalidMFACode
)

// LoginInput carries credentials submitted to POST {path}/login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// RegisterInput carries fields submitted to POST {path}/register.
type RegisterInput struct {
	Name                 string `json:"name"`
	Email                string `json:"email"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// ResetPasswordInput carries fields submitted to POST {path}/password-reset/{token}.
type ResetPasswordInput struct {
	Token                string `json:"token"`
	Email                string `json:"email"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// ProfileInput carries fields submitted to PUT {base}/profile.
type ProfileInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// PasswordUpdateInput carries fields submitted to PUT {base}/profile/password.
type PasswordUpdateInput struct {
	CurrentPassword      string `json:"current_password"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// MFAStatus describes a user's multi-factor authentication and verification state.
type MFAStatus struct {
	Enabled            bool     `json:"enabled"`
	Required           bool     `json:"required"`
	Methods            []string `json:"methods,omitempty"`
	RecoveryCodesCount int      `json:"recovery_codes_count,omitempty"`
	EmailVerified      bool     `json:"email_verified"`
}

// TOTPSetup holds a newly generated base32 TOTP secret, otpauth:// QR provisioning URI,
// and an inline SVG QR code rendered server-side without external dependencies.
type TOTPSetup struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioning_uri"`
	QRSVG           string `json:"qr_svg,omitempty"`
}

// EmailOTPProvider is optionally implemented by AuthProvider to send and verify
// single-use numeric email OTP codes during the MFA challenge flow.
type EmailOTPProvider interface {
	SendEmailOTP(r *web.Request, user PanelUser) error
	VerifyEmailOTP(r *web.Request, user PanelUser, code string) error
}

// AuthProvider handles panel authentication, registration, password reset, email
// verification, user profile updates, and multi-factor authentication.
// Embed BaseAuthProvider to implement only the methods your panel enables.
type AuthProvider interface {
	ResolveUser(r *web.Request) (PanelUser, bool)
	Login(r *web.Request, input LoginInput) (PanelUser, error)
	Logout(r *web.Request) error
	Register(r *web.Request, input RegisterInput) (PanelUser, error)
	SendPasswordReset(r *web.Request, email string) error
	ResetPassword(r *web.Request, input ResetPasswordInput) error
	SendVerificationEmail(r *web.Request, user PanelUser) error
	VerifyEmail(r *web.Request, user PanelUser, id, hash string) error
	IsEmailVerified(ctx context.Context, user PanelUser) bool
	UpdateProfile(r *web.Request, user PanelUser, input ProfileInput) error
	UpdatePassword(r *web.Request, user PanelUser, input PasswordUpdateInput) error
	MFAStatus(ctx context.Context, user PanelUser) (MFAStatus, error)
	SetupTOTP(r *web.Request, user PanelUser) (TOTPSetup, error)
	EnableTOTP(r *web.Request, user PanelUser, secret, code string) ([]string, error)
	DisableMFA(r *web.Request, user PanelUser, password string) error
	VerifyMFA(r *web.Request, user PanelUser, code string) error
	RegenerateRecoveryCodes(r *web.Request, user PanelUser) ([]string, error)
}

// PasswordVerifier is optionally implemented by AuthProvider to verify a user's current
// password (for example, when an Action requires password confirmation).
type PasswordVerifier interface {
	CheckPassword(r *web.Request, user PanelUser, password string) bool
}

// BaseAuthProvider provides safe default implementations for every AuthProvider method
// so custom providers can embed it and override only the flows they support.
type BaseAuthProvider struct{}

func (BaseAuthProvider) ResolveUser(*web.Request) (PanelUser, bool) { return nil, false }
func (BaseAuthProvider) Login(*web.Request, LoginInput) (PanelUser, error) {
	return nil, ErrAuthNotSupported
}
func (BaseAuthProvider) Logout(*web.Request) error { return nil }
func (BaseAuthProvider) Register(*web.Request, RegisterInput) (PanelUser, error) {
	return nil, ErrAuthNotSupported
}
func (BaseAuthProvider) SendPasswordReset(*web.Request, string) error { return ErrAuthNotSupported }
func (BaseAuthProvider) ResetPassword(*web.Request, ResetPasswordInput) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) SendVerificationEmail(*web.Request, PanelUser) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) VerifyEmail(*web.Request, PanelUser, string, string) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) IsEmailVerified(context.Context, PanelUser) bool { return true }
func (BaseAuthProvider) UpdateProfile(*web.Request, PanelUser, ProfileInput) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) UpdatePassword(*web.Request, PanelUser, PasswordUpdateInput) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) MFAStatus(context.Context, PanelUser) (MFAStatus, error) {
	return MFAStatus{EmailVerified: true}, nil
}
func (BaseAuthProvider) SetupTOTP(*web.Request, PanelUser) (TOTPSetup, error) {
	return TOTPSetup{}, ErrAuthNotSupported
}
func (BaseAuthProvider) EnableTOTP(*web.Request, PanelUser, string, string) ([]string, error) {
	return nil, ErrAuthNotSupported
}
func (BaseAuthProvider) DisableMFA(*web.Request, PanelUser, string) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) VerifyMFA(*web.Request, PanelUser, string) error {
	return ErrAuthNotSupported
}
func (BaseAuthProvider) RegenerateRecoveryCodes(*web.Request, PanelUser) ([]string, error) {
	return nil, ErrAuthNotSupported
}

// MFARecord stores persisted TOTP and recovery-code state for a user.
type MFARecord struct {
	TOTPSecret         string
	Enabled            bool
	Required           bool
	RecoveryCodeHashes []string
}

// MFAStore persists per-user MFA configuration (TOTP secret + hashed recovery codes).
type MFAStore interface {
	LoadMFA(ctx context.Context, userID string) (MFARecord, error)
	SaveMFA(ctx context.Context, userID string, rec MFARecord) error
	DeleteMFA(ctx context.Context, userID string) error
}

// MemoryMFAStore is a thread-safe in-memory MFAStore suitable for tests and prototyping.
type MemoryMFAStore struct {
	mu      sync.RWMutex
	records map[string]MFARecord
}

// NewMemoryMFAStore creates an empty thread-safe MemoryMFAStore.
func NewMemoryMFAStore() *MemoryMFAStore {
	return &MemoryMFAStore{records: make(map[string]MFARecord)}
}

func (s *MemoryMFAStore) LoadMFA(_ context.Context, userID string) (MFARecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.records[userID]
	if len(rec.RecoveryCodeHashes) > 0 {
		rec.RecoveryCodeHashes = append([]string(nil), rec.RecoveryCodeHashes...)
	}
	return rec, nil
}

func (s *MemoryMFAStore) SaveMFA(_ context.Context, userID string, rec MFARecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := rec
	if len(rec.RecoveryCodeHashes) > 0 {
		cp.RecoveryCodeHashes = append([]string(nil), rec.RecoveryCodeHashes...)
	}
	s.records[userID] = cp
	return nil
}

func (s *MemoryMFAStore) DeleteMFA(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, userID)
	return nil
}

// LaravelAuthConfig customizes LaravelAuthProvider[U].
type LaravelAuthConfig[U any] struct {
	// WrapUser converts *U into PanelUser. When nil, *U (or U) must implement PanelUser directly.
	WrapUser func(*U) PanelUser
	// CreateUser constructs a new U model during registration given the plaintext input and bcrypt passwordHash.
	CreateUser func(ctx context.Context, input RegisterInput, passwordHash string) (U, error)
	// UpdateUserProfile mutates *U during profile updates before persisting with model.Save.
	UpdateUserProfile func(ctx context.Context, user *U, input ProfileInput) error
	// SendResetLink delivers password reset links generated by go.laravel.com/auth.SendResetLinkWith.
	SendResetLink func(ctx context.Context, user *U, link string) error
	// SendVerificationLink delivers email verification links generated by go.laravel.com/auth.SendVerificationLinkWith.
	SendVerificationLink func(ctx context.Context, user *U, link string) error
	// SendEmailOTP delivers a single-use numeric email OTP code during the MFA challenge flow.
	SendEmailOTP func(ctx context.Context, user PanelUser, code string) error
	// EmailOTPTTL sets the lifetime of issued email OTP codes (defaults to 10 minutes).
	EmailOTPTTL time.Duration
	// TOTPIssuer sets the issuer name shown in authenticator apps (defaults to "Filago").
	TOTPIssuer string
	// MFAStore persists TOTP secrets and recovery-code hashes (defaults to an in-memory store).
	MFAStore MFAStore
	// RequireMFA forces MFA enrollment/verification for all users even if they have not enabled TOTP yet.
	RequireMFA bool
	// Now optionally overrides the clock used for TOTP verification (defaults to time.Now).
	Now func() time.Time
}

type emailOTPEntry struct {
	hash      string
	expiresAt time.Time
}

// LaravelAuthProvider[U] integrates Official Laravel Go's go.laravel.com/auth,
// go.laravel.com/hash, go.laravel.com/model, go.laravel.com/rate, and Filago's
// security/mfa.go into any Filago Panel.
type LaravelAuthProvider[U any] struct {
	cfg          LaravelAuthConfig[U]
	mfaStore     MFAStore
	mfaMu        sync.Mutex
	usedTOTPStep map[string]int64
	emailOTPs    map[string]emailOTPEntry
}

// NewLaravelAuthProvider constructs a generic LaravelAuthProvider[U].
func NewLaravelAuthProvider[U any](cfg ...LaravelAuthConfig[U]) *LaravelAuthProvider[U] {
	var c LaravelAuthConfig[U]
	if len(cfg) > 0 {
		c = cfg[0]
	}
	if c.TOTPIssuer == "" {
		c.TOTPIssuer = "Filago"
	}
	if c.EmailOTPTTL <= 0 {
		c.EmailOTPTTL = 10 * time.Minute
	}
	store := c.MFAStore
	if store == nil {
		store = NewMemoryMFAStore()
	}
	return &LaravelAuthProvider[U]{
		cfg:          c,
		mfaStore:     store,
		usedTOTPStep: make(map[string]int64),
		emailOTPs:    make(map[string]emailOTPEntry),
	}
}

// WithLaravelAuth attaches a LaravelAuthProvider[U] to panel and enables its UserResolver.
func WithLaravelAuth[U any](p *Panel, cfg ...LaravelAuthConfig[U]) *Panel {
	var c LaravelAuthConfig[U]
	if len(cfg) > 0 {
		c = cfg[0]
	}
	if c.TOTPIssuer == "" && p != nil && p.brandName != "" {
		c.TOTPIssuer = p.brandName
	}
	return p.WithAuthProvider(NewLaravelAuthProvider[U](c))
}

func (a *LaravelAuthProvider[U]) now() time.Time {
	if a.cfg.Now != nil {
		return a.cfg.Now()
	}
	return time.Now()
}

func (a *LaravelAuthProvider[U]) wrapUser(u *U) (PanelUser, bool) {
	if u == nil {
		return nil, false
	}
	if a.cfg.WrapUser != nil {
		pu := a.cfg.WrapUser(u)
		return pu, pu != nil
	}
	if pu, ok := any(u).(PanelUser); ok {
		return pu, true
	}
	if pu, ok := any(*u).(PanelUser); ok {
		return pu, true
	}
	return nil, false
}

func (a *LaravelAuthProvider[U]) currentModel(ctx context.Context) (u *U) {
	defer func() {
		if recover() != nil {
			u = nil
		}
	}()
	return auth.User[U](ctx)
}

func (a *LaravelAuthProvider[U]) ResolveUser(r *web.Request) (PanelUser, bool) {
	if r == nil {
		return nil, false
	}
	return a.wrapUser(a.currentModel(r.Context()))
}

func (a *LaravelAuthProvider[U]) Login(r *web.Request, input LoginInput) (PanelUser, error) {
	if err := auth.Attempt(r, input.Email, input.Password, input.Remember); err != nil {
		var inputErr *web.InputError
		if errors.As(err, &inputErr) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	u, ok := a.ResolveUser(r)
	if !ok {
		return nil, ErrInvalidCredentials
	}
	return u, nil
}

func (a *LaravelAuthProvider[U]) Logout(r *web.Request) error {
	return auth.Logout(r)
}

func (a *LaravelAuthProvider[U]) Register(r *web.Request, input RegisterInput) (PanelUser, error) {
	hashed, err := hashPasswordSafely(r.Context(), input.Password)
	if err != nil {
		return nil, err
	}
	var rec U
	if a.cfg.CreateUser != nil {
		rec, err = a.cfg.CreateUser(r.Context(), input, hashed)
		if err != nil {
			return nil, err
		}
	} else {
		// A user model without a name column is valid, so only the credentials are required.
		_ = data.WritePath(&rec, "name", input.Name)
		if err := data.WritePath(&rec, "email", input.Email); err != nil {
			return nil, fmt.Errorf("filago: store registration email: %w", err)
		}
		if err := data.WritePath(&rec, "password", hashed); err != nil {
			return nil, fmt.Errorf("filago: store registration password: %w", err)
		}
	}
	if err := model.Create(r.Context(), &rec); err != nil {
		return nil, err
	}
	if err := auth.Login[U](r, &rec, false); err != nil {
		return nil, err
	}
	pu, ok := a.wrapUser(&rec)
	if !ok {
		return nil, fmt.Errorf("filago: user type %T does not implement PanelUser", rec)
	}
	return pu, nil
}

func (a *LaravelAuthProvider[U]) SendPasswordReset(r *web.Request, email string) error {
	if a.cfg.SendResetLink == nil {
		return ErrAuthNotSupported
	}
	return auth.SendResetLinkWith[U](r, email, a.cfg.SendResetLink)
}

func (a *LaravelAuthProvider[U]) ResetPassword(r *web.Request, input ResetPasswordInput) error {
	_, err := auth.ResetPassword[U](r, input.Email, input.Token, input.Password)
	if err != nil {
		var inputErr *web.InputError
		if errors.As(err, &inputErr) {
			return ErrInvalidResetToken
		}
		return err
	}
	return nil
}

func (a *LaravelAuthProvider[U]) SendVerificationEmail(r *web.Request, _ PanelUser) error {
	if a.cfg.SendVerificationLink == nil {
		return ErrAuthNotSupported
	}
	u := a.currentModel(r.Context())
	if u == nil {
		return auth.ErrUnauthenticated
	}
	return auth.SendVerificationLinkWith[U](r, u, a.cfg.SendVerificationLink)
}

func (a *LaravelAuthProvider[U]) VerifyEmail(r *web.Request, _ PanelUser, _, _ string) error {
	_, err := auth.VerifyEmail[U](r)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidVerification, err)
	}
	return nil
}

func (a *LaravelAuthProvider[U]) IsEmailVerified(ctx context.Context, user PanelUser) bool {
	if u := a.currentModel(ctx); u != nil {
		if v, ok := data.ReadPath(*u, "email_verified"); ok {
			if b, isBool := v.(bool); isBool {
				return b
			}
		}
		if v, ok := data.ReadPath(*u, "email_verified_at"); ok {
			switch ts := v.(type) {
			case *time.Time:
				return ts != nil && !ts.IsZero()
			case time.Time:
				return !ts.IsZero()
			default:
				return v != nil
			}
		}
	}
	if user != nil {
		if v, ok := data.ReadPath(user, "email_verified"); ok {
			if b, isBool := v.(bool); isBool {
				return b
			}
		}
	}
	return true
}

func (a *LaravelAuthProvider[U]) UpdateProfile(r *web.Request, _ PanelUser, input ProfileInput) error {
	u := a.currentModel(r.Context())
	if u == nil {
		return auth.ErrUnauthenticated
	}
	if a.cfg.UpdateUserProfile != nil {
		return a.cfg.UpdateUserProfile(r.Context(), u, input)
	}
	if input.Name != "" {
		_ = data.WritePath(u, "name", input.Name)
	}
	if input.Email != "" {
		if err := data.WritePath(u, "email", input.Email); err != nil {
			return fmt.Errorf("filago: store profile email: %w", err)
		}
	}
	return model.Save(r.Context(), u)
}

func (a *LaravelAuthProvider[U]) UpdatePassword(r *web.Request, _ PanelUser, input PasswordUpdateInput) error {
	if !auth.CheckPassword(r, input.CurrentPassword) {
		return ErrInvalidCredentials
	}
	return auth.UpdatePassword(r, input.Password)
}

func (a *LaravelAuthProvider[U]) CheckPassword(r *web.Request, _ PanelUser, password string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return auth.CheckPassword(r, password)
}

func (a *LaravelAuthProvider[U]) MFAStatus(ctx context.Context, user PanelUser) (MFAStatus, error) {
	rec, err := a.mfaStore.LoadMFA(ctx, user.FilagoID())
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
	secret, err := security.GenerateTOTPSecret()
	if err != nil {
		return TOTPSetup{}, err
	}
	account := user.FilagoName()
	if account == "" {
		account = user.FilagoID()
	}
	uri := security.TOTPProvisioningURI(secret, account, security.TOTPConfig{
		Issuer: a.cfg.TOTPIssuer,
	})
	qrSVG, _ := security.GenerateQRCodeSVG(uri)
	return TOTPSetup{
		Secret:          secret,
		ProvisioningURI: uri,
		QRSVG:           qrSVG,
	}, nil
}

func (a *LaravelAuthProvider[U]) EnableTOTP(r *web.Request, user PanelUser, secret, code string) ([]string, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, ErrInvalidMFACode
	}
	step, ok := security.VerifyTOTPStep(secret, code, a.now(), security.TOTPConfig{Issuer: a.cfg.TOTPIssuer})
	if !ok {
		return nil, ErrInvalidMFACode
	}
	plain, hashes, err := security.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	if err := a.mfaStore.SaveMFA(r.Context(), user.FilagoID(), MFARecord{
		TOTPSecret:         secret,
		Enabled:            true,
		Required:           a.cfg.RequireMFA,
		RecoveryCodeHashes: hashes,
	}); err != nil {
		return nil, err
	}
	if a.usedTOTPStep == nil {
		a.usedTOTPStep = make(map[string]int64)
	}
	a.usedTOTPStep[user.FilagoID()] = step
	return plain, nil
}

func (a *LaravelAuthProvider[U]) DisableMFA(r *web.Request, user PanelUser, password string) error {
	if strings.TrimSpace(password) == "" || !a.CheckPassword(r, user, password) {
		return ErrInvalidCredentials
	}
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	delete(a.usedTOTPStep, user.FilagoID())
	delete(a.emailOTPs, user.FilagoID())
	return a.mfaStore.DeleteMFA(r.Context(), user.FilagoID())
}

func (a *LaravelAuthProvider[U]) SendEmailOTP(r *web.Request, user PanelUser) error {
	if a.cfg.SendEmailOTP == nil {
		return ErrAuthNotSupported
	}
	code, err := security.GenerateNumericOTP(6)
	if err != nil {
		return err
	}
	ttl := a.cfg.EmailOTPTTL
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	a.mfaMu.Lock()
	if a.emailOTPs == nil {
		a.emailOTPs = make(map[string]emailOTPEntry)
	}
	a.emailOTPs[user.FilagoID()] = emailOTPEntry{
		hash:      security.HashRecoveryCode(code),
		expiresAt: a.now().Add(ttl),
	}
	a.mfaMu.Unlock()

	if err := a.cfg.SendEmailOTP(r.Context(), user, code); err != nil {
		a.mfaMu.Lock()
		delete(a.emailOTPs, user.FilagoID())
		a.mfaMu.Unlock()
		return err
	}
	return nil
}

func (a *LaravelAuthProvider[U]) VerifyEmailOTP(_ *web.Request, user PanelUser, code string) error {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	return a.verifyEmailOTPLocked(user.FilagoID(), code)
}

func (a *LaravelAuthProvider[U]) verifyEmailOTPLocked(userID, code string) error {
	entry, ok := a.emailOTPs[userID]
	if !ok {
		return ErrInvalidMFACode
	}
	if a.now().After(entry.expiresAt) {
		delete(a.emailOTPs, userID)
		return ErrInvalidMFACode
	}
	candidate := security.HashRecoveryCode(code)
	if subtle.ConstantTimeCompare([]byte(candidate), []byte(entry.hash)) != 1 {
		return ErrInvalidMFACode
	}
	delete(a.emailOTPs, userID)
	return nil
}

func (a *LaravelAuthProvider[U]) VerifyMFA(r *web.Request, user PanelUser, code string) error {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()

	userID := user.FilagoID()
	rec, err := a.mfaStore.LoadMFA(r.Context(), userID)
	if err != nil {
		return err
	}
	if rec.Enabled && rec.TOTPSecret != "" {
		if step, ok := security.VerifyTOTPStep(rec.TOTPSecret, code, a.now(), security.TOTPConfig{Issuer: a.cfg.TOTPIssuer}); ok {
			if last, seen := a.usedTOTPStep[userID]; seen && step <= last {
				return ErrInvalidMFACode
			}
			if a.usedTOTPStep == nil {
				a.usedTOTPStep = make(map[string]int64)
			}
			a.usedTOTPStep[userID] = step
			return nil
		}
		if idx := security.VerifyRecoveryCode(code, rec.RecoveryCodeHashes); idx >= 0 {
			next := make([]string, 0, len(rec.RecoveryCodeHashes)-1)
			next = append(next, rec.RecoveryCodeHashes[:idx]...)
			next = append(next, rec.RecoveryCodeHashes[idx+1:]...)
			rec.RecoveryCodeHashes = next
			if err := a.mfaStore.SaveMFA(r.Context(), userID, rec); err != nil {
				return err
			}
			return nil
		}
	}
	if a.cfg.SendEmailOTP != nil {
		if err := a.verifyEmailOTPLocked(userID, code); err == nil {
			return nil
		}
	}
	return ErrInvalidMFACode
}

func (a *LaravelAuthProvider[U]) RegenerateRecoveryCodes(r *web.Request, user PanelUser) ([]string, error) {
	a.mfaMu.Lock()
	defer a.mfaMu.Unlock()
	rec, err := a.mfaStore.LoadMFA(r.Context(), user.FilagoID())
	if err != nil {
		return nil, err
	}
	if !rec.Enabled {
		return nil, ErrMFARequired
	}
	plain, hashes, err := security.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	rec.RecoveryCodeHashes = hashes
	if err := a.mfaStore.SaveMFA(r.Context(), user.FilagoID(), rec); err != nil {
		return nil, err
	}
	return plain, nil
}

func hashPasswordSafely(ctx context.Context, password string) (hashed string, err error) {
	defer func() {
		if recover() != nil {
			hashed, err = (hash.Hasher{}).Make(password)
		}
	}()
	return hash.Make(ctx, password)
}

// -----------------------------------------------------------------------------
// Panel Auth, Registration, Password Reset, Verification, Profile & MFA Handlers
// -----------------------------------------------------------------------------

func (p *Panel) mfaSessionKey() string {
	return "filago_mfa_verified:" + p.id
}

func (p *Panel) pendingTOTPSessionKey() string {
	return "filago_mfa_pending_totp:" + p.id
}

func (p *Panel) isSessionMFAVerified(r *web.Request, userID string) bool {
	if r == nil || !r.HasSession() || userID == "" {
		return false
	}
	v, ok := r.Session().Get(p.mfaSessionKey()).(string)
	return ok && v == userID
}

func (p *Panel) markSessionMFAVerified(r *web.Request, userID string) {
	if r != nil && r.HasSession() && userID != "" {
		r.Session().Put(p.mfaSessionKey(), userID)
	}
}

func (p *Panel) clearSessionMFA(r *web.Request) {
	if r != nil && r.HasSession() {
		r.Session().Forget(p.mfaSessionKey())
		r.Session().Forget(p.pendingTOTPSessionKey())
	}
}

func (p *Panel) authURLConfig(baseURL string) *wire.AuthURLConfig {
	cfg := &wire.AuthURLConfig{}
	anyEnabled := false
	if p.loginOn {
		cfg.Login = p.path + "/login"
		anyEnabled = true
	}
	if p.loginOn || p.authProvider != nil {
		cfg.Logout = p.path + "/logout"
		anyEnabled = true
	}
	if p.registrationOn {
		cfg.Register = p.path + "/register"
		anyEnabled = true
	}
	if p.passwordResetOn {
		cfg.PasswordReset = p.path + "/password-reset"
		anyEnabled = true
	}
	if p.emailVerificationOn {
		cfg.EmailVerify = p.path + "/email/verify"
		cfg.EmailVerifyResend = p.path + "/email/verification-notification"
		anyEnabled = true
	}
	if p.profileOn {
		cfg.Profile = baseURL + "/profile"
		anyEnabled = true
	}
	if p.mfaOn {
		cfg.MFA = p.path + "/mfa"
		anyEnabled = true
	}
	if !anyEnabled {
		return nil
	}
	return cfg
}

func (p *Panel) postAuthLandingURL(r *web.Request, user PanelUser) string {
	if p.tenant != nil && user != nil && !p.isSubdomainTenanted() {
		if tenants, err := p.tenant.UserTenants(r.Context(), user); err == nil && len(tenants) > 0 {
			return p.path + "/" + tenants[0].TenantSlug()
		}
		if _, ok := p.tenant.(TenantRegistrar); ok {
			return p.path + "/tenants/new"
		}
	}
	return p.path
}

func (p *Panel) handleAuthPage(mode string) web.Handler {
	return func(r *web.Request) *web.Response {
		authURLs := p.authURLConfig(p.path)
		wireMode := mode
		switch mode {
		case "password_reset_confirm":
			wireMode = "password_reset"
		case "email_verify":
			wireMode = "verify_email"
		}
		props := inertia.Props{
			"mode":                 wireMode,
			"panel_id":             p.id,
			"brand_name":           p.brandName,
			"brand_logo":           p.brandLogo,
			"dark_mode_brand_logo": p.darkModeBrandLogo,
			"brand_logo_height":    p.brandLogoHeight,
			"mfa_enabled":          p.mfaOn,
			"registration":         p.registrationOn,
			"password_reset":       p.passwordResetOn,
			"colors":               p.colors,
			"dark_mode":            p.darkMode,
			"dir":                  p.dir,
			"csrf_token":           csrfToken(r),
			"auth_urls":            authURLs,
		}
		if authURLs != nil {
			if authURLs.Login != "" {
				props["login_url"] = authURLs.Login
			}
			if authURLs.Register != "" {
				props["register_url"] = authURLs.Register
			}
			if authURLs.PasswordReset != "" {
				props["password_reset_url"] = authURLs.PasswordReset
			}
		}
		switch mode {
		case "login":
			props["submit_url"] = p.path + "/login"
		case "register":
			props["submit_url"] = p.path + "/register"
		case "password_reset":
			props["submit_url"] = p.path + "/password-reset"
		case "password_reset_confirm":
			tok := r.PathValue("token")
			props["token"] = tok
			props["email"] = r.URL.Query().Get("email")
			props["submit_url"] = p.path + "/password-reset/" + tok
		case "email_verify":
			props["resend_url"] = p.path + "/email/verification-notification"
			props["submit_url"] = p.path + "/email/verification-notification"
		case "mfa":
			props["submit_url"] = p.path + "/mfa"
			props["mfa_setup_url"] = p.path + "/mfa/setup"
			props["mfa_enable_url"] = p.path + "/mfa/enable"
			if _, ok := p.authProvider.(EmailOTPProvider); ok {
				props["mfa_email_otp_url"] = p.path + "/mfa/email-otp/send"
			}
			if user, ok := p.resolveUser(r); ok && p.authProvider != nil {
				status, err := p.authProvider.MFAStatus(r.Context(), user)
				if err != nil {
					return web.Abort(http.StatusServiceUnavailable)
				}
				props["mfa_methods"] = status.Methods
				props["mfa_enrollment_required"] = status.Required && !status.Enabled
			}
		}
		if r.HasSession() {
			if rawErrs, ok := r.Session().Get("_filago_auth_errors").(string); ok && rawErrs != "" {
				var parsed map[string][]string
				if err := json.Unmarshal([]byte(rawErrs), &parsed); err == nil && len(parsed) > 0 {
					props["errors"] = parsed
				}
			}
			if flashedEmail, ok := r.Session().Get("_filago_auth_email").(string); ok && flashedEmail != "" {
				if existing, _ := props["email"].(string); existing == "" {
					props["email"] = flashedEmail
				}
			}
		}
		return inertia.Render("Filago/Auth", props)
	}
}

func decodeAuthInput[T any](r *web.Request) (T, error) {
	var out T
	if r.IsJSON() {
		if err := r.JSONInto(&out); err != nil {
			return out, err
		}
		return out, nil
	}
	if err := r.JSONInto(&out); err == nil {
		return out, nil
	}
	return r.Bind[T]()
}

func authThrottleKey(panelID, flow, discriminator, ip string) string {
	return fmt.Sprintf("filago:auth:%s:%s:%s|%s", panelID, flow, strings.ToLower(strings.TrimSpace(discriminator)), ip)
}

// memoryRateLimiter provides a fail-closed in-memory fixed-window fallback when
// go.laravel.com/rate has no store configured in the request context.
type memoryRateLimiter struct {
	mu      sync.Mutex
	entries map[string]memLimitBucket
	// sweepAt is the entry count at which the next new key first removes expired entries.
	sweepAt int
}

const memoryRateLimiterSweepSize = 1024

type memLimitBucket struct {
	count   int
	resetAt time.Time
}

func newMemoryRateLimiter() *memoryRateLimiter {
	return &memoryRateLimiter{entries: make(map[string]memLimitBucket), sweepAt: memoryRateLimiterSweepSize}
}

func parseRateLimitSpec(limit rate.Limit) (int, time.Duration) {
	maxAttempts := 5
	window := time.Minute
	raw := limit.String()
	if maxStr, durStr, ok := strings.Cut(raw, "/"); ok {
		if n, err := strconv.Atoi(maxStr); err == nil && n > 0 {
			maxAttempts = n
		}
		if d, err := time.ParseDuration(durStr); err == nil && d > 0 {
			window = d
		}
	}
	return maxAttempts, window
}

func (m *memoryRateLimiter) check(key string, limit rate.Limit) *rate.TooManyAttemptsError {
	maxAttempts, _ := parseRateLimitSpec(limit)
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.entries[key]
	if !ok || now.After(b.resetAt) {
		return nil
	}
	if b.count >= maxAttempts {
		return &rate.TooManyAttemptsError{
			Limit:      maxAttempts,
			RetryAfter: time.Until(b.resetAt),
		}
	}
	return nil
}

func (m *memoryRateLimiter) hit(key string, limit rate.Limit) {
	_, window := parseRateLimitSpec(limit)
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.entries[key]
	if !ok || now.After(b.resetAt) {
		if len(m.entries) >= m.sweepAt {
			maps.DeleteFunc(m.entries, func(_ string, b memLimitBucket) bool { return now.After(b.resetAt) })
			m.sweepAt = max(memoryRateLimiterSweepSize, 2*len(m.entries))
		}
		m.entries[key] = memLimitBucket{count: 1, resetAt: now.Add(window)}
		return
	}
	b.count++
	m.entries[key] = b
}

func (m *memoryRateLimiter) clear(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, key)
}

func (p *Panel) rateLimiterFallback() *memoryRateLimiter {
	p.rateLimitOnce.Do(func() {
		p.rateLimiter = newMemoryRateLimiter()
	})
	return p.rateLimiter
}

// withLaravelRate runs fn against go.laravel.com/rate. It reports false when the
// request context has no rate store, which that package signals with a panic.
func withLaravelRate(fn func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fn()
	return true
}

func (p *Panel) checkRateLimit(ctx context.Context, key string, limit rate.Limit) *rate.TooManyAttemptsError {
	var tooMany *rate.TooManyAttemptsError
	if !withLaravelRate(func() {
		_, err := rate.Check(ctx, key, limit)
		errors.As(err, &tooMany)
	}) {
		return p.rateLimiterFallback().check(key, limit)
	}
	return tooMany
}

func (p *Panel) hitRateLimit(ctx context.Context, key string, limit rate.Limit) {
	if !withLaravelRate(func() { _ = rate.Hit(ctx, key, limit) }) {
		p.rateLimiterFallback().hit(key, limit)
	}
}

func (p *Panel) clearRateLimit(ctx context.Context, key string) {
	if !withLaravelRate(func() { _ = rate.Clear(ctx, key) }) {
		p.rateLimiterFallback().clear(key)
	}
}

// authErrorForRequest returns a 422 JSON payload for API clients, or flashes
// validation errors into the Laravel session and redirects back (PRG) for
// browser HTML/Inertia form submissions so inline errors render cleanly.
func (p *Panel) authErrorForRequest(r *web.Request, errs map[string][]string, email string) *web.Response {
	if wantsPlainJSON(r) {
		return validationErrorResponse(errs)
	}
	if r.HasSession() {
		if encoded, err := json.Marshal(errs); err == nil {
			r.Session().Flash("_filago_auth_errors", string(encoded))
		}
		if strings.TrimSpace(email) != "" {
			r.Session().Flash("_filago_auth_email", strings.TrimSpace(email))
		}
		return web.Redirect(r.URL.Path)
	}
	return validationErrorResponse(errs)
}

func (p *Panel) handleLoginSubmit(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	input, err := decodeAuthInput[LoginInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	errs := make(map[string][]string)
	if strings.TrimSpace(input.Email) == "" {
		errs["email"] = []string{"Email is required."}
	}
	if input.Password == "" {
		errs["password"] = []string{"Password is required."}
	}
	if len(errs) > 0 {
		return p.authErrorForRequest(r, errs, input.Email)
	}

	ipLimit := rate.PerMinute(5)
	acctLimit := rate.PerMinute(10)
	tKey := authThrottleKey(p.id, "login", input.Email, r.IP())
	acctKey := authThrottleKey(p.id, "login_acct", input.Email, "")
	tma := p.checkRateLimit(r.Context(), tKey, ipLimit)
	if tma == nil {
		tma = p.checkRateLimit(r.Context(), acctKey, acctLimit)
	}
	if tma != nil {
		msg := fmt.Sprintf("Too many login attempts. Please try again in %d seconds.", int(tma.RetryAfter.Seconds())+1)
		if wantsPlainJSON(r) {
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"error":        tma.Error(),
				"errors": map[string][]string{
					"email": {msg},
				},
			}).WithStatus(http.StatusTooManyRequests)
		}
		return p.authErrorForRequest(r, map[string][]string{"email": {msg}}, input.Email)
	}

	user, err := p.authProvider.Login(r, input)
	if err != nil || user == nil {
		p.hitRateLimit(r.Context(), tKey, ipLimit)
		p.hitRateLimit(r.Context(), acctKey, acctLimit)
		// Never leak internal DB/auth errors on login failure.
		return p.authErrorForRequest(r, map[string][]string{"email": {ErrInvalidCredentials.Error()}}, input.Email)
	}

	if !user.CanAccessPanel(r.Context(), p.id) {
		_ = p.authProvider.Logout(r)
		p.hitRateLimit(r.Context(), tKey, ipLimit)
		p.hitRateLimit(r.Context(), acctKey, acctLimit)
		return web.Abort(http.StatusForbidden)
	}

	p.clearRateLimit(r.Context(), tKey)
	p.clearRateLimit(r.Context(), acctKey)
	p.clearSessionMFA(r)

	dest := p.postAuthLandingURL(r, user)
	mfaPending := false
	mfaEnrollmentRequired := false
	if p.mfaOn {
		status, err := p.authProvider.MFAStatus(r.Context(), user)
		if err != nil {
			// Fail closed: never bypass MFA if status lookup fails.
			return web.Abort(http.StatusServiceUnavailable)
		}
		if status.Enabled || status.Required {
			mfaPending = true
			mfaEnrollmentRequired = status.Required && !status.Enabled
			dest = p.path + "/mfa"
		}
	}
	if !mfaPending && p.emailVerificationOn && !p.authProvider.IsEmailVerified(r.Context(), user) {
		dest = p.path + "/email/verify"
	}

	if wantsPlainJSON(r) {
		resp := map[string]any{
			"wire_version": wire.Version,
			"mfa_required": mfaPending,
			"redirect_url": dest,
			"user": wire.UserSummary{
				ID:        user.FilagoID(),
				Name:      user.FilagoName(),
				AvatarURL: user.FilagoAvatarURL(),
			},
		}
		if mfaEnrollmentRequired {
			resp["mfa_enrollment_required"] = true
		}
		return web.JSON(resp)
	}
	return web.Redirect(dest)
}

func (p *Panel) handleLogout(r *web.Request) *web.Response {
	if p.authProvider != nil {
		if err := p.authProvider.Logout(r); err != nil {
			return web.Fail(err)
		}
	}
	p.clearSessionMFA(r)
	dest := p.path + "/login"
	if !p.loginOn {
		dest = "/"
	}
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"redirect_url": dest,
		})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleRegisterSubmit(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	input, err := decodeAuthInput[RegisterInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	errs := make(map[string][]string)
	if strings.TrimSpace(input.Name) == "" {
		errs["name"] = []string{"Name is required."}
	}
	if strings.TrimSpace(input.Email) == "" || !strings.Contains(input.Email, "@") {
		errs["email"] = []string{"A valid email address is required."}
	}
	if len(input.Password) < 8 {
		errs["password"] = []string{"Password must be at least 8 characters."}
	}
	if input.PasswordConfirmation != "" && input.Password != input.PasswordConfirmation {
		errs["password_confirmation"] = []string{"Password confirmation does not match."}
	}
	if len(errs) > 0 {
		return p.authErrorForRequest(r, errs, input.Email)
	}

	limit := rate.PerMinute(5)
	ipKey := authThrottleKey(p.id, "register", "", r.IP())
	if tma := p.checkRateLimit(r.Context(), ipKey, limit); tma != nil {
		if wantsPlainJSON(r) {
			return web.JSON(map[string]any{"wire_version": wire.Version, "error": tma.Error()}).WithStatus(http.StatusTooManyRequests)
		}
		return p.authErrorForRequest(r, map[string][]string{"email": {tma.Error()}}, input.Email)
	}
	p.hitRateLimit(r.Context(), ipKey, limit)

	user, err := p.authProvider.Register(r, input)
	if err != nil || user == nil {
		// Generic error avoids leaking internal DB details or enabling account enumeration.
		return p.authErrorForRequest(r, map[string][]string{"email": {"Unable to complete registration. Please verify your details and try again."}}, input.Email)
	}

	dest := p.postAuthLandingURL(r, user)
	if p.emailVerificationOn && !p.authProvider.IsEmailVerified(r.Context(), user) {
		_ = p.authProvider.SendVerificationEmail(r, user)
		dest = p.path + "/email/verify"
	} else if p.mfaOn {
		status, err := p.authProvider.MFAStatus(r.Context(), user)
		if err != nil {
			return web.Abort(http.StatusServiceUnavailable)
		}
		if status.Enabled || status.Required {
			dest = p.path + "/mfa"
		}
	}

	if wantsPlainJSON(r) {
		return web.Created(map[string]any{
			"wire_version": wire.Version,
			"redirect_url": dest,
			"user": wire.UserSummary{
				ID:        user.FilagoID(),
				Name:      user.FilagoName(),
				AvatarURL: user.FilagoAvatarURL(),
			},
		})
	}
	return web.Redirect(dest)
}

func (p *Panel) handlePasswordResetRequest(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	payload, err := decodeAuthInput[struct {
		Email string `json:"email"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if strings.TrimSpace(payload.Email) == "" || !strings.Contains(payload.Email, "@") {
		return p.authErrorForRequest(r, map[string][]string{"email": {"A valid email address is required."}}, payload.Email)
	}

	limit := rate.PerMinute(5)
	tKey := authThrottleKey(p.id, "password_reset", payload.Email, r.IP())
	acctKey := authThrottleKey(p.id, "password_reset_acct", payload.Email, "")
	tma := p.checkRateLimit(r.Context(), tKey, limit)
	if tma == nil {
		tma = p.checkRateLimit(r.Context(), acctKey, rate.PerMinute(10))
	}
	if tma != nil {
		if wantsPlainJSON(r) {
			return web.JSON(map[string]any{"wire_version": wire.Version, "error": tma.Error()}).WithStatus(http.StatusTooManyRequests)
		}
		return p.authErrorForRequest(r, map[string][]string{"email": {tma.Error()}}, payload.Email)
	}
	p.hitRateLimit(r.Context(), tKey, limit)
	p.hitRateLimit(r.Context(), acctKey, rate.PerMinute(10))

	if err := p.authProvider.SendPasswordReset(r, payload.Email); err != nil {
		if errors.Is(err, ErrAuthNotSupported) {
			return web.Abort(http.StatusNotImplemented)
		}
		// Avoid account enumeration or leaking internal DB errors: still emit a generic response.
	}
	p.flashSuccess(r, "If an account exists for that email, a password reset link has been sent.")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"status":       "sent",
		})
	}
	return web.Redirect(p.path + "/password-reset")
}

func (p *Panel) handlePasswordResetSubmit(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	input, err := decodeAuthInput[ResetPasswordInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if tok := r.PathValue("token"); tok != "" {
		input.Token = tok
	}

	errs := make(map[string][]string)
	if strings.TrimSpace(input.Email) == "" {
		errs["email"] = []string{"Email is required."}
	}
	if strings.TrimSpace(input.Token) == "" {
		errs["token"] = []string{"Reset token is required."}
	}
	if len(input.Password) < 8 {
		errs["password"] = []string{"Password must be at least 8 characters."}
	}
	if input.PasswordConfirmation != "" && input.Password != input.PasswordConfirmation {
		errs["password_confirmation"] = []string{"Password confirmation does not match."}
	}
	if len(errs) > 0 {
		return p.authErrorForRequest(r, errs, input.Email)
	}

	if err := p.authProvider.ResetPassword(r, input); err != nil {
		// Never leak internal error strings during password reset confirmation.
		return p.authErrorForRequest(r, map[string][]string{"email": {ErrInvalidResetToken.Error()}}, input.Email)
	}
	p.flashSuccess(r, "Password has been reset")
	dest := p.path + "/login"
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"redirect_url": dest,
		})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleEmailVerifyResend(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := p.resolveUser(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	limit := rate.PerMinute(6)
	tKey := authThrottleKey(p.id, "email_verify", user.FilagoID(), r.IP())
	if tma := p.checkRateLimit(r.Context(), tKey, limit); tma != nil {
		return web.JSON(map[string]any{"wire_version": wire.Version, "error": tma.Error()}).WithStatus(http.StatusTooManyRequests)
	}
	p.hitRateLimit(r.Context(), tKey, limit)

	if err := p.authProvider.SendVerificationEmail(r, user); err != nil {
		return web.Fail(err)
	}
	p.flashSuccess(r, "Verification email sent")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "status": "sent"})
	}
	return web.Redirect(p.path + "/email/verify")
}

func (p *Panel) handleEmailVerifyConfirm(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := p.resolveUser(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	id := r.PathValue("id")
	hashVal := r.PathValue("hash")
	if err := p.authProvider.VerifyEmail(r, user, id, hashVal); err != nil {
		return web.Abort(http.StatusForbidden)
	}
	dest := p.postAuthLandingURL(r, user)
	p.flashSuccess(r, "Email verified")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "verified": true, "redirect_url": dest})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleMFAEmailOTPSend(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	eop, ok := p.authProvider.(EmailOTPProvider)
	if !ok {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := p.resolveUser(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	if !user.CanAccessPanel(r.Context(), p.id) {
		return web.Abort(http.StatusForbidden)
	}

	limit := rate.PerMinute(3)
	tKey := authThrottleKey(p.id, "email_otp_send", user.FilagoID(), r.IP())
	acctKey := authThrottleKey(p.id, "email_otp_send_acct", user.FilagoID(), "")
	tma := p.checkRateLimit(r.Context(), tKey, limit)
	if tma == nil {
		tma = p.checkRateLimit(r.Context(), acctKey, rate.PerMinute(5))
	}
	if tma != nil {
		return web.JSON(map[string]any{"wire_version": wire.Version, "error": tma.Error()}).WithStatus(http.StatusTooManyRequests)
	}
	p.hitRateLimit(r.Context(), tKey, limit)
	p.hitRateLimit(r.Context(), acctKey, rate.PerMinute(5))

	if err := eop.SendEmailOTP(r, user); err != nil {
		return web.Fail(err)
	}
	p.flashSuccess(r, "Verification code sent to your email")
	return web.JSON(map[string]any{
		"wire_version": wire.Version,
		"sent":         true,
	})
}

func (p *Panel) handleMFAChallengeSubmit(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := p.resolveUser(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	if !user.CanAccessPanel(r.Context(), p.id) {
		return web.Abort(http.StatusForbidden)
	}
	payload, err := decodeAuthInput[struct {
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
		Method       string `json:"method"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	code := strings.TrimSpace(payload.Code)
	errField := "code"
	if code == "" {
		code = strings.TrimSpace(payload.RecoveryCode)
		if code != "" {
			errField = "recovery_code"
		}
	}
	if code == "" {
		return p.authErrorForRequest(r, map[string][]string{"code": {"Verification code is required."}}, "")
	}

	ipLimit := rate.PerMinute(5)
	acctLimit := rate.PerMinute(8)
	tKey := authThrottleKey(p.id, "mfa", user.FilagoID(), r.IP())
	acctKey := authThrottleKey(p.id, "mfa_acct", user.FilagoID(), "")
	tma := p.checkRateLimit(r.Context(), tKey, ipLimit)
	if tma == nil {
		tma = p.checkRateLimit(r.Context(), acctKey, acctLimit)
	}
	if tma != nil {
		if wantsPlainJSON(r) {
			return web.JSON(map[string]any{"wire_version": wire.Version, "error": tma.Error()}).WithStatus(http.StatusTooManyRequests)
		}
		return p.authErrorForRequest(r, map[string][]string{errField: {tma.Error()}}, "")
	}

	var verifyErr error
	if strings.EqualFold(strings.TrimSpace(payload.Method), "email_otp") {
		if eop, ok := p.authProvider.(EmailOTPProvider); ok {
			verifyErr = eop.VerifyEmailOTP(r, user, code)
		} else {
			verifyErr = ErrInvalidMFACode
		}
	} else {
		verifyErr = p.authProvider.VerifyMFA(r, user, code)
	}
	if verifyErr != nil {
		p.hitRateLimit(r.Context(), tKey, ipLimit)
		p.hitRateLimit(r.Context(), acctKey, acctLimit)
		return p.authErrorForRequest(r, map[string][]string{errField: {ErrInvalidMFACode.Error()}}, "")
	}

	p.clearRateLimit(r.Context(), tKey)
	p.clearRateLimit(r.Context(), acctKey)
	p.markSessionMFAVerified(r, user.FilagoID())
	dest := p.postAuthLandingURL(r, user)
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"verified":     true,
			"redirect_url": dest,
		})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleProfileShow(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	tenant, _ := CurrentTenant(r.Context())
	baseURL := p.activeBaseURL(tenant)

	var mfaStatus MFAStatus
	if p.authProvider != nil {
		st, err := p.authProvider.MFAStatus(r.Context(), user)
		if err != nil {
			return web.Abort(http.StatusServiceUnavailable)
		}
		mfaStatus = st
	}

	email := ""
	if v, ok := data.ReadPath(user, "email"); ok && v != nil {
		email = fmt.Sprint(v)
	}

	return inertia.Render("Filago/Profile", inertia.Props{
		"title":      "Profile",
		"csrf_token": csrfToken(r),
		"user": map[string]any{
			"id":         user.FilagoID(),
			"name":       user.FilagoName(),
			"email":      email,
			"avatar_url": user.FilagoAvatarURL(),
		},
		"mfa_enabled":      p.mfaOn,
		"mfa_confirmed":    mfaStatus.Enabled,
		"mfa_status":       mfaStatus,
		"profile_url":      baseURL + "/profile",
		"password_url":     baseURL + "/profile/password",
		"mfa_url":          baseURL + "/profile/mfa",
		"mfa_setup_url":    baseURL + "/profile/mfa/setup",
		"mfa_enable_url":   baseURL + "/profile/mfa/enable",
		"mfa_disable_url":  baseURL + "/profile/mfa",
		"mfa_recovery_url": baseURL + "/profile/mfa/recovery-codes",
	})
}

func (p *Panel) handleProfileUpdate(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[ProfileInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	errs := make(map[string][]string)
	if strings.TrimSpace(input.Name) == "" {
		errs["name"] = []string{"Name is required."}
	}
	if strings.TrimSpace(input.Email) == "" || !strings.Contains(input.Email, "@") {
		errs["email"] = []string{"A valid email address is required."}
	}
	if len(errs) > 0 {
		return validationErrorResponse(errs)
	}

	if err := p.authProvider.UpdateProfile(r, user, input); err != nil {
		return validationErrorResponse(map[string][]string{"email": {"Unable to update profile."}})
	}
	p.flashSuccess(r, "Profile updated")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "ok": true})
	}
	tenant, _ := CurrentTenant(r.Context())
	return web.Redirect(p.activeBaseURL(tenant) + "/profile")
}

func (p *Panel) handleProfilePasswordUpdate(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[PasswordUpdateInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	errs := make(map[string][]string)
	if input.CurrentPassword == "" {
		errs["current_password"] = []string{"Current password is required."}
	}
	if len(input.Password) < 8 {
		errs["password"] = []string{"New password must be at least 8 characters."}
	}
	if input.PasswordConfirmation != "" && input.Password != input.PasswordConfirmation {
		errs["password_confirmation"] = []string{"Password confirmation does not match."}
	}
	if len(errs) > 0 {
		return validationErrorResponse(errs)
	}

	if err := p.authProvider.UpdatePassword(r, user, input); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			return validationErrorResponse(map[string][]string{"current_password": {ErrInvalidCredentials.Error()}})
		}
		return validationErrorResponse(map[string][]string{"password": {"Unable to update password."}})
	}
	p.flashSuccess(r, "Password updated")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "ok": true})
	}
	tenant, _ := CurrentTenant(r.Context())
	return web.Redirect(p.activeBaseURL(tenant) + "/profile")
}

func (p *Panel) handleProfileMFASetup(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := CurrentUser(r.Context())
	if !ok || user == nil {
		user, ok = p.resolveUser(r)
		if !ok {
			return web.Abort(http.StatusUnauthorized)
		}
	}
	if abort := p.guardMFAEnrollment(r, user); abort != nil {
		return abort
	}
	setup, err := p.authProvider.SetupTOTP(r, user)
	if err != nil {
		return web.Fail(err)
	}
	qrSVG := setup.QRSVG
	if qrSVG == "" && setup.ProvisioningURI != "" {
		qrSVG, _ = security.GenerateQRCodeSVG(setup.ProvisioningURI)
	}
	if r.HasSession() {
		r.Session().Put(p.pendingTOTPSessionKey(), setup.Secret)
	}
	return web.JSON(map[string]any{
		"wire_version":     wire.Version,
		"secret":           setup.Secret,
		"qr_uri":           setup.ProvisioningURI,
		"provisioning_uri": setup.ProvisioningURI,
		"qr_svg":           qrSVG,
	})
}

func (p *Panel) handleProfileMFAEnable(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, ok := CurrentUser(r.Context())
	if !ok || user == nil {
		user, ok = p.resolveUser(r)
		if !ok {
			return web.Abort(http.StatusUnauthorized)
		}
	}
	payload, err := decodeAuthInput[struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	return p.enableProfileMFA(r, user, payload.Secret, payload.Code)
}

// guardMFAEnrollment stops a session that has passed only the password step from
// replacing a second factor that is already enabled. It returns nil when the user
// may enroll.
func (p *Panel) guardMFAEnrollment(r *web.Request, user PanelUser) *web.Response {
	if !p.mfaOn || p.isSessionMFAVerified(r, user.FilagoID()) {
		return nil
	}
	status, err := p.authProvider.MFAStatus(r.Context(), user)
	if err != nil {
		// Fail closed: never allow enrollment when the MFA store lookup fails.
		return web.Abort(http.StatusServiceUnavailable)
	}
	if !status.Enabled {
		return nil
	}
	return web.JSON(map[string]any{
		"wire_version": wire.Version,
		"error":        ErrMFARequired.Error(),
		"redirect_url": p.path + "/mfa",
	}).WithStatus(http.StatusForbidden)
}

func (p *Panel) enableProfileMFA(r *web.Request, user PanelUser, secret, code string) *web.Response {
	if abort := p.guardMFAEnrollment(r, user); abort != nil {
		return abort
	}
	secret = strings.TrimSpace(secret)
	if secret == "" && r.HasSession() {
		if pending, ok := r.Session().Get(p.pendingTOTPSessionKey()).(string); ok {
			secret = pending
		}
	}
	if secret == "" || strings.TrimSpace(code) == "" {
		return validationErrorResponse(map[string][]string{"code": {"Verification code is required."}})
	}
	recoveryCodes, err := p.authProvider.EnableTOTP(r, user, secret, code)
	if err != nil {
		return validationErrorResponse(map[string][]string{"code": {ErrInvalidMFACode.Error()}})
	}
	if r.HasSession() {
		r.Session().Forget(p.pendingTOTPSessionKey())
	}
	p.markSessionMFAVerified(r, user.FilagoID())
	return web.JSON(map[string]any{
		"wire_version":   wire.Version,
		"enabled":        true,
		"confirmed":      true,
		"recovery_codes": recoveryCodes,
		"redirect_url":   p.postAuthLandingURL(r, user),
	})
}

func (p *Panel) handleProfileMFAAction(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	payload, err := decodeAuthInput[struct {
		Action   string `json:"action"`
		Secret   string `json:"secret"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	switch strings.ToLower(strings.TrimSpace(payload.Action)) {
	case "setup":
		return p.handleProfileMFASetup(r)
	case "confirm", "enable":
		return p.enableProfileMFA(r, user, payload.Secret, payload.Code)
	case "disable":
		if strings.TrimSpace(payload.Password) == "" {
			return validationErrorResponse(map[string][]string{"password": {"Current password is required."}})
		}
		if err := p.authProvider.DisableMFA(r, user, payload.Password); err != nil {
			if errors.Is(err, ErrInvalidCredentials) {
				return validationErrorResponse(map[string][]string{"password": {ErrInvalidCredentials.Error()}})
			}
			return web.Fail(err)
		}
		p.clearSessionMFA(r)
		return web.JSON(map[string]any{"wire_version": wire.Version, "enabled": false, "confirmed": false})
	case "regenerate":
		return p.handleProfileMFARecoveryCodes(r)
	default:
		return web.Abort(http.StatusBadRequest)
	}
}

func (p *Panel) handleProfileMFADisable(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	payload, err := decodeAuthInput[struct {
		Password string `json:"password"`
	}](r)
	if err != nil || strings.TrimSpace(payload.Password) == "" {
		return validationErrorResponse(map[string][]string{"password": {"Current password is required."}})
	}

	if err := p.authProvider.DisableMFA(r, user, payload.Password); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			return validationErrorResponse(map[string][]string{"password": {ErrInvalidCredentials.Error()}})
		}
		return web.Fail(err)
	}
	p.clearSessionMFA(r)
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "enabled": false})
	}
	return web.NoContent()
}

func (p *Panel) handleProfileMFARecoveryCodes(r *web.Request) *web.Response {
	if p.authProvider == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	codes, err := p.authProvider.RegenerateRecoveryCodes(r, user)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"wire_version":   wire.Version,
		"recovery_codes": codes,
	})
}
