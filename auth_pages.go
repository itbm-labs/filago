package filago

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

// The session keys that carry the result of a browser form to the next page.
const (
	authErrorsSessionKey = "_filago_auth_errors"
	authEmailSessionKey  = "_filago_auth_email"
)

// authURLConfig returns the URLs of the sign-in features that are on, or nil when all are off.
func (p *Panel) authURLConfig(baseURL string) *wire.AuthURLConfig {
	var cfg wire.AuthURLConfig
	if p.loginOn {
		cfg.Login = p.path + "/login"
	}
	if p.canSignOut() {
		cfg.Logout = p.path + "/logout"
	}
	if p.registrationOn {
		cfg.Register = p.path + "/register"
	}
	if p.passwordResetOn {
		cfg.PasswordReset = p.path + "/password-reset"
	}
	if p.emailVerificationOn {
		cfg.EmailVerify = p.path + "/email/verify"
		cfg.EmailVerifyResend = p.path + "/email/verification-notification"
	}
	if p.profileOn {
		cfg.Profile = baseURL + "/profile"
	}
	if p.mfaOn {
		cfg.MFA = p.path + "/mfa"
	}
	if cfg == (wire.AuthURLConfig{}) {
		return nil
	}
	return &cfg
}

// renderAuthPage renders an auth page. The mode selects the form.
func (p *Panel) renderAuthPage(r *web.Request, mode, submitURL string, extra inertia.Props) *web.Response {
	props := inertia.Props{
		"mode":                 mode,
		"submit_url":           submitURL,
		"panel_id":             p.id,
		"brand_name":           p.brandName,
		"brand_logo":           p.brandLogo,
		"dark_mode_brand_logo": p.darkModeBrandLogo,
		"brand_logo_height":    p.brandLogoHeight,
		"colors":               p.colors,
		"dark_mode":            p.darkMode,
		"locale":               p.locale,
		"dir":                  p.dir,
		"csrf_token":           csrfToken(r),
		"auth_urls":            p.authURLConfig(p.path),
		"translations":         p.uiTranslations(),
	}
	for key, value := range extra {
		props[key] = value
	}
	if r.HasSession() {
		if encoded, _ := r.Session().Get(authErrorsSessionKey).(string); encoded != "" {
			var errs map[string][]string
			if err := json.Unmarshal([]byte(encoded), &errs); err != nil {
				r.Report(fmt.Errorf("filago: decode auth errors: %w", err))
			}
			props["errors"] = errs
		}
		if email, _ := r.Session().Get(authEmailSessionKey).(string); email != "" {
			props["email"] = email
		}
	}
	return inertia.Render("Filago/Auth", props)
}

// handleGuestPage shows the page for a user who is not signed in, such as sign-in and
// registration. A signed-in user goes to the panel.
func (p *Panel) handleGuestPage(mode, submitURL string) web.Handler {
	return func(r *web.Request) *web.Response {
		if user, ok := p.resolveUser(r); ok && user.CanAccessPanel(r.Context(), p.id) {
			return web.Redirect(p.landingURL(r, user))
		}
		return p.renderAuthPage(r, mode, submitURL, nil)
	}
}

func (p *Panel) handlePasswordResetPage(r *web.Request) *web.Response {
	return p.renderAuthPage(r, "password_reset", p.path+"/password-reset", nil)
}

func (p *Panel) handlePasswordResetConfirmPage(r *web.Request) *web.Response {
	token := r.PathValue("token")
	return p.renderAuthPage(r, "password_reset", p.path+"/password-reset/"+url.PathEscape(token), inertia.Props{
		"token": token,
		"email": r.URL.Query().Get("email"),
	})
}

func (p *Panel) handleEmailVerifyPage(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if p.authProvider.IsEmailVerified(r.Context(), user) {
		return web.Redirect(p.landingURL(r, user))
	}
	return p.renderAuthPage(r, "verify_email", p.path+"/email/verification-notification", nil)
}

// decodeAuthInput decodes a form that a browser or an API client sends.
func decodeAuthInput[T any](r *web.Request) (T, error) {
	if !r.IsJSON() {
		return r.Bind[T]()
	}
	var input T
	err := r.JSONInto(&input)
	return input, err
}

// minPasswordLength is the minimum number of characters in a new password.
const minPasswordLength = 8

// passwordErrors adds the errors for a new password and its confirmation to errs.
func (p *Panel) passwordErrors(errs map[string][]string, password, confirmation string) {
	switch {
	case utf8.RuneCountInString(password) < minPasswordLength:
		errs["password"] = []string{p.message("auth.password_min", map[string]any{"min": minPasswordLength})}
	case len(password) > hash.MaxBytes:
		errs["password"] = []string{p.message("auth.password_max", nil)}
	}
	if password != confirmation {
		errs["password_confirmation"] = []string{p.message("auth.password_confirmation", nil)}
	}
}

func validEmail(email string) bool {
	return strings.Contains(strings.TrimSpace(email), "@")
}

// reportAuthFailure reports err when it is not an expected result of wrong input. The user
// gets a general message, so the log is the only place that shows the cause.
func reportAuthFailure(r *web.Request, err error) {
	for _, expected := range []error{ErrInvalidCredentials, ErrInvalidResetToken, ErrInvalidVerification, ErrInvalidMFACode} {
		if errors.Is(err, expected) {
			return
		}
	}
	if _, wrongInput := errors.AsType[*web.InputError](err); err != nil && !wrongInput {
		r.Report(err)
	}
}

// authFailure returns the errors of an auth form as JSON to an API client. A browser goes
// back to the form, which shows the errors.
func (p *Panel) authFailure(r *web.Request, errs map[string][]string, email string) *web.Response {
	if wantsPlainJSON(r) || !r.HasSession() {
		return validationErrorResponse(errs)
	}
	encoded, err := json.Marshal(errs)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Flash(authErrorsSessionKey, string(encoded))
	if email = strings.TrimSpace(email); email != "" {
		r.Session().Flash(authEmailSessionKey, email)
	}
	return web.Redirect(r.URL.Path)
}

// authFieldError is authFailure for one message.
func (p *Panel) authFieldError(r *web.Request, field, messageKey, email string) *web.Response {
	return p.authFailure(r, map[string][]string{field: {p.message(messageKey, nil)}}, email)
}

// signedInResponse sends a user who signed in to dest.
func signedInResponse(r *web.Request, user PanelUser, step signInStep, status int) *web.Response {
	if !wantsPlainJSON(r) {
		return web.Redirect(step.url)
	}
	body := map[string]any{
		"wire_version": wire.Version,
		"mfa_required": step.mfaRequired,
		"redirect_url": step.url,
		"user": wire.UserSummary{
			ID:        user.FilagoID(),
			Name:      user.FilagoName(),
			AvatarURL: user.FilagoAvatarURL(),
		},
	}
	if step.enrollmentRequired {
		body["mfa_enrollment_required"] = true
	}
	return web.JSON(body).WithStatus(status)
}

func (p *Panel) handleLoginSubmit(r *web.Request) *web.Response {
	input, err := decodeAuthInput[LoginInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	errs := make(map[string][]string)
	if strings.TrimSpace(input.Email) == "" {
		errs["email"] = []string{p.message("auth.email_required", nil)}
	}
	if input.Password == "" {
		errs["password"] = []string{p.message("auth.password_required", nil)}
	}
	if len(errs) > 0 {
		return p.authFailure(r, errs, input.Email)
	}

	limits := p.authLimits(r, "login", input.Email, 5, 10)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, "email", input.Email)
	}
	user, err := p.authProvider.Login(r, input)
	if err != nil || user == nil {
		p.hitAttempts(r.Context(), limits)
		reportAuthFailure(r, err)
		return p.authFieldError(r, "email", "auth.failed", input.Email)
	}
	if !user.CanAccessPanel(r.Context(), p.id) {
		if err := p.authProvider.Logout(r); err != nil {
			return web.Fail(err)
		}
		p.hitAttempts(r.Context(), limits)
		return web.Abort(http.StatusForbidden)
	}

	p.clearAttempts(r.Context(), limits)
	p.clearSessionMFA(r)
	step, denied := p.nextSignInStep(r, user, p.authProvider.IsEmailVerified(r.Context(), user))
	if denied != nil {
		return denied
	}
	return signedInResponse(r, user, step, http.StatusOK)
}

func (p *Panel) handleLogout(r *web.Request) *web.Response {
	if p.authProvider != nil {
		if err := p.authProvider.Logout(r); err != nil {
			return web.Fail(err)
		}
	}
	p.clearSessionMFA(r)
	dest := "/"
	if p.loginOn {
		dest = p.path + "/login"
	}
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "redirect_url": dest})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleRegisterSubmit(r *web.Request) *web.Response {
	input, err := decodeAuthInput[RegisterInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	errs := make(map[string][]string)
	if strings.TrimSpace(input.Name) == "" {
		errs["name"] = []string{p.message("auth.name_required", nil)}
	}
	if !validEmail(input.Email) {
		errs["email"] = []string{p.message("auth.email_invalid", nil)}
	}
	p.passwordErrors(errs, input.Password, input.PasswordConfirmation)
	if len(errs) > 0 {
		return p.authFailure(r, errs, input.Email)
	}

	limits := []attemptLimit{{key: p.attemptKey("register", "", r.IP()), perMinute: 5}}
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, "email", input.Email)
	}
	p.hitAttempts(r.Context(), limits)

	user, err := p.authProvider.Register(r, input)
	if err != nil || user == nil {
		// The general message does not tell whether an account has this address.
		reportAuthFailure(r, err)
		return p.authFieldError(r, "email", "auth.registration_failed", input.Email)
	}

	verified := p.authProvider.IsEmailVerified(r.Context(), user)
	if p.emailVerificationOn && !verified {
		// The user can ask for the email again on the next page.
		reportAuthFailure(r, p.authProvider.SendVerificationEmail(r, user))
	}
	step, denied := p.nextSignInStep(r, user, verified)
	if denied != nil {
		return denied
	}
	return signedInResponse(r, user, step, http.StatusCreated)
}

func (p *Panel) handlePasswordResetRequest(r *web.Request) *web.Response {
	input, err := decodeAuthInput[struct {
		Email string `json:"email"`
	}](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if !validEmail(input.Email) {
		return p.authFieldError(r, "email", "auth.email_invalid", input.Email)
	}

	limits := p.authLimits(r, "password_reset", input.Email, 5, 10)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, "email", input.Email)
	}
	p.hitAttempts(r.Context(), limits)

	if err := p.authProvider.SendPasswordReset(r, input.Email); err != nil {
		if errors.Is(err, ErrAuthNotSupported) {
			return web.Abort(http.StatusNotImplemented)
		}
		// The response is the same for every address, so that it does not show who has an account.
		reportAuthFailure(r, err)
	}
	p.flashSuccess(r, "messages.reset_link_sent")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "status": "sent"})
	}
	return web.Redirect(p.path + "/password-reset")
}

func (p *Panel) handlePasswordResetSubmit(r *web.Request) *web.Response {
	input, err := decodeAuthInput[ResetPasswordInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	input.Token = r.PathValue("token")

	errs := make(map[string][]string)
	if strings.TrimSpace(input.Email) == "" {
		errs["email"] = []string{p.message("auth.email_required", nil)}
	}
	p.passwordErrors(errs, input.Password, input.PasswordConfirmation)
	if len(errs) > 0 {
		return p.authFailure(r, errs, input.Email)
	}

	limits := p.authLimits(r, "password_reset_confirm", input.Email, 5, 10)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, "email", input.Email)
	}
	if err := p.authProvider.ResetPassword(r, input); err != nil {
		p.hitAttempts(r.Context(), limits)
		reportAuthFailure(r, err)
		return p.authFieldError(r, "email", "auth.token_invalid", input.Email)
	}
	p.clearAttempts(r.Context(), limits)
	p.flashSuccess(r, "messages.password_reset")
	dest := p.path
	if p.loginOn {
		dest = p.path + "/login"
	}
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "redirect_url": dest})
	}
	return web.Redirect(dest)
}

func (p *Panel) handleEmailVerifyResend(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	limits := p.authLimits(r, "email_verify", user.FilagoID(), 6, 12)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttledForm(r, tooMany, "email", "")
	}
	p.hitAttempts(r.Context(), limits)

	if err := p.authProvider.SendVerificationEmail(r, user); err != nil {
		return web.Fail(err)
	}
	p.flashSuccess(r, "messages.verification_sent")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "status": "sent"})
	}
	return web.Redirect(p.path + "/email/verify")
}

func (p *Panel) handleEmailVerifyConfirm(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if err := p.authProvider.VerifyEmail(r, user, r.PathValue("id"), r.PathValue("hash")); err != nil {
		reportAuthFailure(r, err)
		return web.Abort(http.StatusForbidden)
	}
	step, denied := p.nextSignInStep(r, user, true)
	if denied != nil {
		return denied
	}
	p.flashSuccess(r, "messages.email_verified")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "verified": true, "redirect_url": step.url})
	}
	return web.Redirect(step.url)
}
