package filago

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

// The Page claims of the forms that register and change a tenant.
const (
	tenantRegistrationClaim = "_tenant_registration"
	tenantProfileClaim      = "_tenant_profile"
)

func (p *Panel) tenantSummary(r *web.Request, tenant Tenant) wire.TenantSummary {
	return wire.TenantSummary{
		ID:   tenant.TenantID(),
		Slug: tenant.TenantSlug(),
		Name: tenant.TenantName(),
		URL:  p.tenantURL(r, tenant),
	}
}

// handleTenantLanding opens the first tenant of the user, or the page that registers one.
func (p *Panel) handleTenantLanding(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	dest := p.landingURL(r, user)
	if dest == p.path {
		return web.Abort(http.StatusForbidden)
	}
	return web.Redirect(dest)
}

func (p *Panel) handleTenantRegistrationPage(registrar TenantRegistrar) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return p.renderTenantForm(r, registrar.RegisterTenantSchema(), newEvalContext(r.Context(), "create"), tenantRegistrationClaim, inertia.Props{
			"title":      p.message("ui.register_tenant", nil),
			"mode":       "register",
			"submit_url": p.tenantRegistrationURL(),
			"method":     "post",
		})
	}
}

func (p *Panel) handleTenantRegistrationStore(registrar TenantRegistrar) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		body, err := decodeFormBody(r)
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		user, _ := CurrentUser(r.Context())
		ec := newEvalContext(r.Context(), "create")
		ec.State = body.State
		var tenant Tenant
		if res := saveForm(r, registrar.RegisterTenantSchema(), ec, func(state map[string]any) error {
			var err error
			tenant, err = registrar.CreateTenant(r.Context(), user, state)
			return err
		}); res != nil {
			return res
		}

		p.flashSuccess(r, "messages.tenant_created")
		dest := p.tenantURL(r, tenant)
		if wantsPlainJSON(r) {
			return web.Created(map[string]any{
				"wire_version": wire.Version,
				"tenant":       p.tenantSummary(r, tenant),
				"redirect_url": dest,
			})
		}
		return web.Redirect(dest)
	}
}

// tenantProfileContext returns the context for the profile form of the active tenant, with
// its saved state.
func tenantProfileContext(r *web.Request, provider TenantProfileProvider) (*schema.EvalContext, Tenant, error) {
	tenant, ok := CurrentTenant(r.Context())
	if !ok {
		return nil, nil, errPageNotFound
	}
	state, err := provider.HydrateTenant(r.Context(), tenant)
	if err != nil {
		return nil, nil, err
	}
	ec := newEvalContext(r.Context(), "edit")
	ec.RecordKey = tenant.TenantID()
	ec.Record = tenant
	ec.StoredState = state
	return ec, tenant, nil
}

func (p *Panel) handleTenantProfileShow(provider TenantProfileProvider) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		ec, tenant, err := tenantProfileContext(r, provider)
		if err != nil {
			return failureResponse(r, err)
		}
		ec.State = schema.CloneState(ec.StoredState)
		return p.renderTenantForm(r, provider.TenantProfileSchema(), ec, tenantProfileClaim, inertia.Props{
			"title":      p.message("ui.tenant_settings", map[string]any{"name": tenant.TenantName()}),
			"mode":       "profile",
			"submit_url": p.activeBaseURL(tenant) + "/tenant-profile",
			"method":     "put",
			"tenant":     p.tenantSummary(r, tenant),
		})
	}
}

func (p *Panel) handleTenantProfileUpdate(provider TenantProfileProvider) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		body, err := decodeFormBody(r)
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		ec, tenant, err := tenantProfileContext(r, provider)
		if err != nil {
			return failureResponse(r, err)
		}
		ec.State = body.State
		if res := saveForm(r, provider.TenantProfileSchema(), ec, func(state map[string]any) error {
			return provider.UpdateTenant(r.Context(), tenant, state)
		}); res != nil {
			return res
		}
		p.flashSuccess(r, "messages.tenant_saved")
		if wantsPlainJSON(r) {
			return web.JSON(map[string]any{"wire_version": wire.Version, "ok": true})
		}
		return web.Redirect(p.activeBaseURL(tenant) + "/tenant-profile")
	}
}

func (p *Panel) renderTenantForm(r *web.Request, bp *schema.Blueprint, ec *schema.EvalContext, claim string, props inertia.Props) *web.Response {
	token, err := signContextToken(r.Context(), security.ContextClaims{Page: claim, Operation: ec.Operation})
	if err != nil {
		return web.Fail(err)
	}
	payload, err := schema.Evaluate(bp, ec, token, 1)
	if err != nil {
		return web.Fail(err)
	}
	props["csrf_token"] = csrfToken(r)
	props["schema"] = payload
	return inertia.Render("Filago/TenantForm", props)
}
