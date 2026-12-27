package filago

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

func (p *Panel) handleMFAPage(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	status, err := p.authProvider.MFAStatus(r.Context(), user)
	if err != nil {
		return mfaStatusFailure(r, err)
	}
	if (!status.Enabled && !status.Required) || p.isSessionMFAVerified(r, user.FilagoID()) {
		return web.Redirect(p.landingURL(r, user))
	}
	props := inertia.Props{
		"mfa_methods":             status.Methods,
		"mfa_enrollment_required": !status.Enabled,
		"mfa_setup_url":           p.path + "/mfa/setup",
		"mfa_enable_url":          p.path + "/mfa/enable",
	}
	if _, ok := p.authProvider.(EmailOTPProvider); ok {
		props["mfa_email_otp_url"] = p.path + "/mfa/email-otp/send"
	}
	return p.renderAuthPage(r, "mfa", p.path+"/mfa", props)
}

func (p *Panel) handleMFAEmailOTPSend(r *web.Request) *web.Response {
	provider, ok := p.authProvider.(EmailOTPProvider)
	if !ok {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	limits := p.authLimits(r, "email_otp_send", user.FilagoID(), 3, 5)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttled(tooMany, "code")
	}
	p.hitAttempts(r.Context(), limits)

	if err := provider.SendEmailOTP(r, user); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"wire_version": wire.Version, "sent": true})
}

func (p *Panel) handleMFAChallengeSubmit(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[struct {
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
		Method       string `json:"method"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	field, code := "code", strings.TrimSpace(input.Code)
	if recoveryCode := strings.TrimSpace(input.RecoveryCode); code == "" && recoveryCode != "" {
		field, code = "recovery_code", recoveryCode
	}
	if code == "" {
		return p.authFieldError(r, field, "auth.code_required", "")
	}

	limits := p.authLimits(r, "mfa", user.FilagoID(), 5, 8)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, field, "")
	}
	if err := p.verifyMFACode(r, user, input.Method, code); err != nil {
		p.hitAttempts(r.Context(), limits)
		reportAuthFailure(r, err)
		return p.authFieldError(r, field, "auth.code_invalid", "")
	}

	p.clearAttempts(r.Context(), limits)
	p.markSessionMFAVerified(r, user.FilagoID())
	step, denied := p.nextSignInStep(r, user, true)
	if denied != nil {
		return denied
	}
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "verified": true, "redirect_url": step.url})
	}
	return web.Redirect(step.url)
}

func (p *Panel) verifyMFACode(r *web.Request, user PanelUser, method, code string) error {
	if method != "email_otp" {
		return p.authProvider.VerifyMFA(r, user, code)
	}
	provider, ok := p.authProvider.(EmailOTPProvider)
	if !ok {
		return ErrInvalidMFACode
	}
	return provider.VerifyEmailOTP(r, user, code)
}

// guardMFAEnrollment returns a response when user already has MFA. Setup would replace the
// second factor, so the user must first turn MFA off, which needs their password.
func (p *Panel) guardMFAEnrollment(r *web.Request, user PanelUser) *web.Response {
	status, err := p.authProvider.MFAStatus(r.Context(), user)
	if err != nil {
		return mfaStatusFailure(r, err)
	}
	if !status.Enabled {
		return nil
	}
	if !p.isSessionMFAVerified(r, user.FilagoID()) {
		return p.signInStepRequired(r, "auth.mfa_verification_required", signInStep{url: p.path + "/mfa"})
	}
	return web.JSON(map[string]any{
		"wire_version": wire.Version,
		"error":        p.message("auth.mfa_already_enabled", nil),
	}).WithStatus(http.StatusForbidden)
}

func (p *Panel) handleMFASetup(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if denied := p.guardMFAEnrollment(r, user); denied != nil {
		return denied
	}
	if !r.HasSession() {
		return web.Abort(http.StatusNotImplemented)
	}
	setup, err := p.authProvider.SetupTOTP(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if setup.QRSVG == "" && setup.ProvisioningURI != "" {
		// The user can also type the secret, so the page works without the QR code.
		setup.QRSVG, err = security.GenerateQRCodeSVG(setup.ProvisioningURI)
		if err != nil {
			r.Report(err)
		}
	}
	r.Session().Put(p.pendingTOTPSessionKey(), setup.Secret)
	return web.JSON(map[string]any{
		"wire_version":     wire.Version,
		"secret":           setup.Secret,
		"provisioning_uri": setup.ProvisioningURI,
		"qr_svg":           setup.QRSVG,
	})
}

// handleMFAEnable turns on MFA with the secret that handleMFASetup stored in the session. It
// never takes a secret from the client, because an attacker could then enroll an
// authenticator that they control.
func (p *Panel) handleMFAEnable(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if denied := p.guardMFAEnrollment(r, user); denied != nil {
		return denied
	}
	input, err := decodeAuthInput[struct {
		Code string `json:"code"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	codeError := func(messageKey string) *web.Response {
		return validationErrorResponse(map[string][]string{"code": {p.message(messageKey, nil)}})
	}
	if strings.TrimSpace(input.Code) == "" {
		return codeError("auth.code_required")
	}
	var secret string
	if r.HasSession() {
		secret, _ = r.Session().Get(p.pendingTOTPSessionKey()).(string)
	}
	if secret == "" {
		return codeError("auth.setup_expired")
	}

	limits := p.authLimits(r, "mfa_enable", user.FilagoID(), 5, 8)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttled(tooMany, "code")
	}
	recoveryCodes, err := p.authProvider.EnableTOTP(r, user, secret, input.Code)
	if err != nil {
		p.hitAttempts(r.Context(), limits)
		reportAuthFailure(r, err)
		return codeError("auth.code_invalid")
	}
	p.clearAttempts(r.Context(), limits)
	r.Session().Forget(p.pendingTOTPSessionKey())
	p.markSessionMFAVerified(r, user.FilagoID())
	step, denied := p.nextSignInStep(r, user, true)
	if denied != nil {
		return denied
	}
	return web.JSON(map[string]any{
		"wire_version":   wire.Version,
		"enabled":        true,
		"recovery_codes": recoveryCodes,
		"redirect_url":   step.url,
	})
}

type passwordInput struct {
	Password string `json:"password"`
}

// handleMFADisable turns off MFA after it checks the password of the user.
func (p *Panel) handleMFADisable(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[passwordInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if strings.TrimSpace(input.Password) == "" {
		return p.passwordProblem(p.message("auth.current_password_required", nil))
	}
	limits := p.passwordLimits(r, user)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttled(tooMany, "password")
	}
	if err := p.authProvider.DisableMFA(r, user, input.Password); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			p.hitAttempts(r.Context(), limits)
			return p.passwordProblem(p.message("auth.password_wrong", nil))
		}
		return web.Fail(err)
	}
	p.clearAttempts(r.Context(), limits)
	p.clearSessionMFA(r)
	return web.JSON(map[string]any{"wire_version": wire.Version, "enabled": false})
}

// handleMFARecoveryCodes replaces the recovery codes of the user after it checks their
// password, because a recovery code can replace the second factor.
func (p *Panel) handleMFARecoveryCodes(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[passwordInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	problem, ok := p.confirmPassword(r, user, input.Password)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	if problem != "" {
		return p.passwordProblem(problem)
	}
	codes, err := p.authProvider.RegenerateRecoveryCodes(r, user)
	if errors.Is(err, ErrMFANotEnabled) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"wire_version": wire.Version, "recovery_codes": codes})
}

func (p *Panel) passwordProblem(message string) *web.Response {
	return validationErrorResponse(map[string][]string{"password": {message}})
}

// confirmPassword checks the password of a signed-in user before a sensitive operation. It
// returns the message for a password that is not accepted, or "". ok is false when the
// AuthProvider cannot check passwords.
func (p *Panel) confirmPassword(r *web.Request, user PanelUser, password string) (problem string, ok bool) {
	verifier, ok := p.authProvider.(PasswordVerifier)
	if !ok {
		return "", false
	}
	if strings.TrimSpace(password) == "" {
		return p.message("auth.current_password_required", nil), true
	}
	limits := p.passwordLimits(r, user)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttleMessage(tooMany), true
	}
	if !verifier.CheckPassword(r, user, password) {
		p.hitAttempts(r.Context(), limits)
		return p.message("auth.password_wrong", nil), true
	}
	p.clearAttempts(r.Context(), limits)
	return "", true
}

// passwordLimits limits how often a signed-in user can confirm their password, so that a
// person with a stolen session cannot guess it.
func (p *Panel) passwordLimits(r *web.Request, user PanelUser) []attemptLimit {
	return p.authLimits(r, "password_confirm", user.FilagoID(), 5, 10)
}
