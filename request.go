package filago

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

// requestScope adds the resource or the page of a route to the request, and checks that the
// user can open it.
type requestScope func(r *web.Request) (*web.Request, error)

// wrapPublic attaches the panel to a request that needs no signed-in user, such as sign-in
// and password reset.
func (p *Panel) wrapPublic(handler web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		return handler(r.WithContext(context.WithValue(r.Context(), ctxKeyPanel, p)))
	}
}

// wrapSignInStep is for the pages that complete the sign-in. The user function returns the
// user, and checks the steps that come before the page.
func (p *Panel) wrapSignInStep(user func(*web.Request) (PanelUser, *web.Response), handler func(*web.Request) *web.Response) web.Handler {
	return p.applyMiddleware(func(r *web.Request) *web.Response {
		user, denied := user(r)
		if denied != nil {
			return denied
		}
		return handler(withRequestContext(r, p, user, nil, sessionID(r)))
	})
}

// wrapAuthenticated is for the pages that a user opens before they choose a tenant.
func (p *Panel) wrapAuthenticated(handler func(*web.Request) *web.Response) web.Handler {
	return p.applyMiddleware(func(r *web.Request) *web.Response {
		user, denied := p.authenticate(r)
		if denied != nil {
			return denied
		}
		r = withRequestContext(r, p, user, nil, sessionID(r))
		p.shareProps(r, user, nil)
		return handler(r)
	})
}

// wrap is for the routes of a tenant, or for all routes of a panel without tenants.
func (p *Panel) wrap(handler func(*web.Request) *web.Response) web.Handler {
	return p.wrapScoped(nil, handler)
}

func (p *Panel) wrapScoped(scope requestScope, handler func(*web.Request) *web.Response) web.Handler {
	return p.applyMiddleware(func(r *web.Request) *web.Response {
		user, denied := p.authenticate(r)
		if denied != nil {
			return denied
		}
		tenant, denied := p.resolveTenant(r, user)
		if denied != nil {
			return denied
		}
		r = withRequestContext(r, p, user, tenant, sessionID(r))
		if scope != nil {
			scoped, err := scope(r)
			if err != nil {
				return failureResponse(r, err)
			}
			r = scoped
		}
		p.shareProps(r, user, tenant)
		return handler(r)
	})
}

// wrapResource is wrap for a page of res. The parent record of a nested resource limits the
// records of the request.
func (p *Panel) wrapResource(res RegisteredResource, handler func(*web.Request) *web.Response) web.Handler {
	return p.wrapScoped(func(r *web.Request) (*web.Request, error) {
		ctx := context.WithValue(r.Context(), ctxKeyResource, res)
		ctx, err := p.withParentOf(ctx, res, r.PathValue("parent"))
		return r.WithContext(ctx), err
	}, handler)
}

// wrapPage is wrap for a request to page.
func (p *Panel) wrapPage(page Page, handler func(*web.Request) *web.Response) web.Handler {
	return p.wrapScoped(func(r *web.Request) (*web.Request, error) {
		ctx := context.WithValue(r.Context(), ctxKeyPage, page)
		if user, ok := CurrentUser(ctx); !ok || !page.CanAccess(ctx, user) {
			return nil, errForbidden
		}
		return r.WithContext(ctx), nil
	}, handler)
}

// withParentOf returns the context for the records of res. For a nested resource, these are
// the records of the parent record parentKey, which the user must be able to view.
func (p *Panel) withParentOf(ctx context.Context, res RegisteredResource, parentKey string) (context.Context, error) {
	if res.ParentSlug() == "" {
		return ctx, nil
	}
	parent := p.resourceMap[res.ParentSlug()]
	user, _ := CurrentUser(ctx)
	if parentKey == "" || !parent.CanAccess(ctx, user, AbilityView, parentKey) {
		return ctx, errForbidden
	}
	return withParent(ctx, parent.Slug(), parentKey), nil
}

func (p *Panel) resolveUser(r *web.Request) (PanelUser, bool) {
	if p.userResolver != nil {
		return p.userResolver(r)
	}
	if p.authProvider != nil {
		return p.authProvider.ResolveUser(r)
	}
	return nil, false
}

// resolveTenant returns the tenant that the URL of r names, or nil for a panel without
// tenants. The response is not nil when the user cannot use the tenant.
func (p *Panel) resolveTenant(r *web.Request, user PanelUser) (Tenant, *web.Response) {
	if p.tenant == nil {
		return nil, nil
	}
	tenant, err := p.tenant.ResolveTenant(r)
	if err != nil || tenant == nil || !p.tenant.CanAccessTenant(r.Context(), user, tenant.TenantID()) {
		return nil, web.Abort(http.StatusForbidden)
	}
	if billing, ok := p.tenant.(TenantBillingProvider); ok {
		return tenant, billing.EnsureSubscribed(r, tenant)
	}
	return tenant, nil
}

func sessionID(r *web.Request) string {
	if !r.HasSession() {
		return ""
	}
	return r.Session().ID()
}

// shareProps shares the panel props with the page that r renders. They are built only when
// a page renders, so the JSON endpoints do not run the queries for them. A route without
// the Inertia middleware has no shared props, and inertia.Share panics there.
func (p *Panel) shareProps(r *web.Request, user PanelUser, tenant Tenant) {
	defer func() { _ = recover() }()
	inertia.Share(r, "filago", inertia.Lazy(func(context.Context) (wire.SharedProps, error) {
		return p.buildSharedProps(r, user, tenant), nil
	}))
}
