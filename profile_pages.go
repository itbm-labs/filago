package filago

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

func (p *Panel) handleProfileShow(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	url := p.profileURL(r)
	props := inertia.Props{
		"title":      p.message("ui.profile", nil),
		"csrf_token": csrfToken(r),
		"user": map[string]any{
			"id":         user.FilagoID(),
			"name":       user.FilagoName(),
			"email":      emailOf(user),
			"avatar_url": user.FilagoAvatarURL(),
		},
		"profile_url":  url,
		"password_url": url + "/password",
		"mfa_enabled":  p.mfaOn,
	}
	if p.mfaOn {
		status, err := p.authProvider.MFAStatus(r.Context(), user)
		if err != nil {
			return mfaStatusFailure(r, err)
		}
		props["mfa_status"] = status
		props["mfa_url"] = url + "/mfa"
	}
	return inertia.Render("Filago/Profile", props)
}

func (p *Panel) profileURL(r *web.Request) string {
	tenant, _ := CurrentTenant(r.Context())
	return p.activeBaseURL(tenant) + "/profile"
}

func (p *Panel) handleProfileUpdate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[ProfileInput](r)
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
	if len(errs) > 0 {
		return validationErrorResponse(errs)
	}

	if err := p.authProvider.UpdateProfile(r, user, input); err != nil {
		reportAuthFailure(r, err)
		return validationErrorResponse(map[string][]string{"email": {p.message("auth.profile_failed", nil)}})
	}
	return p.profileSaved(r, "messages.profile_updated")
}

func (p *Panel) handleProfilePasswordUpdate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	input, err := decodeAuthInput[PasswordUpdateInput](r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	errs := make(map[string][]string)
	if input.CurrentPassword == "" {
		errs["current_password"] = []string{p.message("auth.current_password_required", nil)}
	}
	p.passwordErrors(errs, input.Password, input.PasswordConfirmation)
	if len(errs) > 0 {
		return validationErrorResponse(errs)
	}

	limits := p.passwordLimits(r, user)
	if tooMany := p.tooManyAttempts(r.Context(), limits); tooMany != nil {
		return p.throttled(tooMany, "current_password")
	}
	if err := p.authProvider.UpdatePassword(r, user, input); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			p.hitAttempts(r.Context(), limits)
			return validationErrorResponse(map[string][]string{"current_password": {p.message("auth.password_wrong", nil)}})
		}
		reportAuthFailure(r, err)
		return validationErrorResponse(map[string][]string{"password": {p.message("auth.password_failed", nil)}})
	}
	p.clearAttempts(r.Context(), limits)
	return p.profileSaved(r, "messages.password_updated")
}

func (p *Panel) profileSaved(r *web.Request, messageKey string) *web.Response {
	p.flashSuccess(r, messageKey)
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "ok": true})
	}
	return web.Redirect(p.profileURL(r))
}
