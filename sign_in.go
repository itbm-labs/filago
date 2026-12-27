package filago

import (
	"fmt"
	"net/http"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

// signInStep is the page that a signed-in user goes to next. This is the page that they asked
// for only when their email address is verified and they passed MFA.
type signInStep struct {
	url                string
	mfaRequired        bool
	enrollmentRequired bool // The user must set up MFA first
}

func (p *Panel) mfaSessionKey() string { return "filago_mfa_verified:" + p.id }

func (p *Panel) pendingTOTPSessionKey() string { return "filago_mfa_pending_totp:" + p.id }

func (p *Panel) intendedURLSessionKey() string { return "filago_intended_url:" + p.id }

func (p *Panel) isSessionMFAVerified(r *web.Request, userID string) bool {
	if !r.HasSession() || userID == "" {
		return false
	}
	verified, _ := r.Session().Get(p.mfaSessionKey()).(string)
	return verified == userID
}

func (p *Panel) markSessionMFAVerified(r *web.Request, userID string) {
	if r.HasSession() && userID != "" {
		r.Session().Put(p.mfaSessionKey(), userID)
	}
}

func (p *Panel) clearSessionMFA(r *web.Request) {
	if r.HasSession() {
		r.Session().Forget(p.mfaSessionKey())
		r.Session().Forget(p.pendingTOTPSessionKey())
	}
}

// rememberIntendedURL saves the page that r asks for, so that the user gets it after sign-in.
func (p *Panel) rememberIntendedURL(r *web.Request) {
	if r.Method == http.MethodGet && r.HasSession() && !wantsPlainJSON(r) {
		r.Session().Put(p.intendedURLSessionKey(), r.FullURL())
	}
}

func (p *Panel) pullIntendedURL(r *web.Request) string {
	if !r.HasSession() {
		return ""
	}
	url, _ := r.Session().Pull[string](p.intendedURLSessionKey())
	return url
}

// signedInUser returns the user of r. The response is not nil when no user is signed in, or
// when the user cannot use the panel.
func (p *Panel) signedInUser(r *web.Request) (PanelUser, *web.Response) {
	user, ok := p.resolveUser(r)
	if !ok {
		if p.loginOn && !wantsPlainJSON(r) {
			p.rememberIntendedURL(r)
			return nil, web.Redirect(p.path + "/login")
		}
		return nil, web.Abort(http.StatusUnauthorized)
	}
	if !user.CanAccessPanel(r.Context(), p.id) {
		return nil, web.Abort(http.StatusForbidden)
	}
	return user, nil
}

// verifiedUser is signedInUser that also requires a verified email address.
func (p *Panel) verifiedUser(r *web.Request) (PanelUser, *web.Response) {
	user, denied := p.signedInUser(r)
	if denied != nil {
		return nil, denied
	}
	if p.emailVerificationOn && !p.authProvider.IsEmailVerified(r.Context(), user) {
		return nil, p.signInStepRequired(r, "auth.email_not_verified", signInStep{url: p.path + "/email/verify"})
	}
	return user, nil
}

// authenticate is verifiedUser that also requires the MFA code of the user.
func (p *Panel) authenticate(r *web.Request) (PanelUser, *web.Response) {
	user, denied := p.verifiedUser(r)
	if denied != nil {
		return nil, denied
	}
	step, denied := p.mfaStep(r, user)
	if denied != nil {
		return nil, denied
	}
	if step.mfaRequired {
		return nil, p.signInStepRequired(r, "auth.mfa_verification_required", step)
	}
	return user, nil
}

// mfaStep returns the MFA step that the session of user still needs. When the MFA status is
// not available, the user might have MFA, so the panel stays closed.
func (p *Panel) mfaStep(r *web.Request, user PanelUser) (signInStep, *web.Response) {
	if !p.mfaOn {
		return signInStep{}, nil
	}
	status, err := p.authProvider.MFAStatus(r.Context(), user)
	if err != nil {
		return signInStep{}, mfaStatusFailure(r, err)
	}
	if (!status.Enabled && !status.Required) || p.isSessionMFAVerified(r, user.FilagoID()) {
		return signInStep{}, nil
	}
	return signInStep{url: p.path + "/mfa", mfaRequired: true, enrollmentRequired: !status.Enabled}, nil
}

func mfaStatusFailure(r *web.Request, err error) *web.Response {
	r.Report(fmt.Errorf("filago: load MFA status: %w", err))
	return web.Abort(http.StatusServiceUnavailable)
}

// signInStepRequired sends the user to the page of step. An API client gets the URL of the
// page.
func (p *Panel) signInStepRequired(r *web.Request, messageKey string, step signInStep) *web.Response {
	if !wantsPlainJSON(r) {
		p.rememberIntendedURL(r)
		return web.Redirect(step.url)
	}
	body := map[string]any{
		"wire_version": wire.Version,
		"error":        p.message(messageKey, nil),
		"redirect_url": step.url,
	}
	if step.enrollmentRequired {
		body["mfa_enrollment_required"] = true
	}
	return web.JSON(body).WithStatus(http.StatusForbidden)
}

// nextSignInStep returns the step after user signed in, or after they completed a step.
func (p *Panel) nextSignInStep(r *web.Request, user PanelUser, emailVerified bool) (signInStep, *web.Response) {
	step, denied := p.mfaStep(r, user)
	if denied != nil {
		return signInStep{}, denied
	}
	switch {
	case p.emailVerificationOn && !emailVerified:
		step.url = p.path + "/email/verify"
	case !step.mfaRequired:
		step.url = p.pullIntendedURL(r)
		if step.url == "" {
			step.url = p.landingURL(r, user)
		}
	}
	return step, nil
}

// landingURL returns the first page of the panel for user. With tenants, this is the page of
// their first tenant, or the page that registers one.
func (p *Panel) landingURL(r *web.Request, user PanelUser) string {
	if p.tenant == nil || p.onTenantHost(r) {
		return p.path
	}
	tenants, err := p.tenant.UserTenants(r.Context(), user)
	if err != nil {
		r.Report(err)
		return p.path
	}
	if len(tenants) > 0 {
		return p.tenantURL(r, tenants[0])
	}
	if _, ok := p.tenant.(TenantRegistrar); ok {
		return p.tenantRegistrationURL()
	}
	return p.path
}
