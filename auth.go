package filago

import (
	"context"
	"errors"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/security"
)

var (
	// ErrAuthNotSupported indicates that the AuthProvider does not support an operation.
	ErrAuthNotSupported = errors.New("filago: auth operation not supported")
	// ErrAuthProviderRequired indicates a panel with sign-in features and no AuthProvider.
	ErrAuthProviderRequired = errors.New("filago: the panel needs an AuthProvider")
	// ErrMFAStoreRequired indicates a panel with MFA and a LaravelAuthProvider without an MFAStore.
	ErrMFAStoreRequired = errors.New("filago: MFA needs LaravelAuthConfig.MFAStore")
	// ErrInvalidCredentials indicates a wrong email address or password.
	ErrInvalidCredentials = errors.New("filago: invalid credentials")
	// ErrInvalidResetToken indicates a password reset token that is not valid or has expired.
	ErrInvalidResetToken = errors.New("filago: invalid password reset token")
	// ErrInvalidVerification indicates an email verification link that is not valid or has expired.
	ErrInvalidVerification = errors.New("filago: invalid verification link")
	// ErrMFANotEnabled indicates an MFA operation for a user without MFA.
	ErrMFANotEnabled = errors.New("filago: multi-factor authentication is not enabled")
	// ErrInvalidMFACode indicates a TOTP, email, or recovery code that is not valid.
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

// TOTPSetup is what a user needs to add their account to an authenticator app.
type TOTPSetup struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioning_uri"`
	// QRSVG is a QR code of ProvisioningURI. The panel makes one when it is empty.
	QRSVG string `json:"qr_svg,omitempty"`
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
