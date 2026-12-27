package filago

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// RegisterRoutes boots the Panel and mounts all of its routes on route.
func (p *Panel) RegisterRoutes(route *routing.Router) error {
	if err := p.Boot(); err != nil {
		return err
	}

	// Sign-in and the choice of a tenant use the domain of the panel. All other routes belong
	// to a tenant, which can have a domain of its own.
	panelRoutes := route
	if p.domain != "" {
		panelRoutes = route.Domain(p.domain)
	}
	tenantRoutes := panelRoutes
	if pattern := p.tenantDomainPattern(); pattern != "" {
		tenantRoutes = route.Domain(pattern)
	}
	base := p.basePrefix()

	p.mountAuth(panelRoutes, route)
	p.mountTenantEntry(panelRoutes)
	p.mountEndpoints(tenantRoutes, base)
	p.mountProfile(tenantRoutes, base)
	p.mountPages(tenantRoutes, base)
	for _, res := range p.resources {
		p.mountResource(tenantRoutes, base, res)
	}
	return nil
}

func (p *Panel) mountAuth(target, all *routing.Router) {
	if p.loginOn {
		target.Get(p.path+"/login", p.wrapPublic(p.handleGuestPage("login", p.path+"/login")))
		target.Post(p.path+"/login", p.wrapPublic(p.handleLoginSubmit))
	}
	if p.canSignOut() {
		target.Post(p.path+"/logout", p.wrapPublic(p.handleLogout))
	}
	if p.registrationOn {
		target.Get(p.path+"/register", p.wrapPublic(p.handleGuestPage("register", p.path+"/register")))
		target.Post(p.path+"/register", p.wrapPublic(p.handleRegisterSubmit))
	}
	if p.passwordResetOn {
		target.Get(p.path+"/password-reset", p.wrapPublic(p.handlePasswordResetPage))
		target.Post(p.path+"/password-reset", p.wrapPublic(p.handlePasswordResetRequest))
		resetForm := target.Get(p.path+"/password-reset/{token}", p.wrapPublic(p.handlePasswordResetConfirmPage))
		if !hasRouteName(all, passwordResetRouteName) {
			resetForm.Name(passwordResetRouteName)
		}
		target.Post(p.path+"/password-reset/{token}", p.wrapPublic(p.handlePasswordResetSubmit)).Name(p.routeName(passwordResetRouteName))
	}
	if p.emailVerificationOn {
		target.Get(p.path+"/email/verify", p.wrapSignInStep(p.signedInUser, p.handleEmailVerifyPage))
		target.Post(p.path+"/email/verification-notification", p.wrapSignInStep(p.signedInUser, p.handleEmailVerifyResend))
		target.Get(p.path+"/email/verify/{id}/{hash}", p.wrapSignInStep(p.signedInUser, p.handleEmailVerifyConfirm)).Name(p.routeName(verificationRouteName))
	}
	if p.mfaOn {
		target.Get(p.path+"/mfa", p.wrapSignInStep(p.verifiedUser, p.handleMFAPage))
		target.Post(p.path+"/mfa", p.wrapSignInStep(p.verifiedUser, p.handleMFAChallengeSubmit))
		target.Post(p.path+"/mfa/setup", p.wrapSignInStep(p.verifiedUser, p.handleMFASetup))
		target.Post(p.path+"/mfa/enable", p.wrapSignInStep(p.verifiedUser, p.handleMFAEnable))
		target.Post(p.path+"/mfa/email-otp/send", p.wrapSignInStep(p.verifiedUser, p.handleMFAEmailOTPSend))
	}
}

// mountTenantEntry mounts the pages that a user opens before they have a tenant.
func (p *Panel) mountTenantEntry(target *routing.Router) {
	if p.tenant == nil {
		return
	}
	target.Get(p.path, p.wrapAuthenticated(p.handleTenantLanding))
	if registrar, ok := p.tenant.(TenantRegistrar); ok {
		target.Get(p.tenantRegistrationURL(), p.wrapAuthenticated(p.handleTenantRegistrationPage(registrar)))
		target.Post(p.tenantRegistrationURL(), p.wrapAuthenticated(p.handleTenantRegistrationStore(registrar)))
		// The form has no tenant yet, so it cannot use the endpoints of a tenant.
		p.mountFormEndpoints(target, p.tenantRegistrationURL(), p.wrapAuthenticated)
	}
}

// mountEndpoints mounts the JSON endpoints that the pages use.
func (p *Panel) mountEndpoints(target *routing.Router, base string) {
	if p.searchOn {
		target.Get(base+"/_search", p.wrap(p.handleGlobalSearch))
	}
	p.mountFormEndpoints(target, base, p.wrap)
	target.Patch(base+"/_table/cell", p.wrap(p.handleTableCellMutation))
	target.Post(base+"/_table/reorder", p.wrap(p.handleTableReorder))
	target.Get(base+"/_relation/table", p.wrap(p.handleRelationTable))
	target.Post(base+"/_action/mount", p.wrap(p.handleActionMount))
	target.Post(base+"/_action/submit", p.wrap(p.handleActionSubmit))
	target.Get(base+"/_exports/download", p.wrap(p.handleExportDownload))
	target.Get(base+"/_imports/failed", p.wrap(p.handleImportFailed))
	target.Get(base+"/_notifications", p.wrap(p.handleNotificationsIndex))
	target.Post(base+"/_notifications/read", p.wrap(p.handleNotificationsRead))
	target.Delete(base+"/_notifications/{id}", p.wrap(p.handleNotificationDelete))
	target.Delete(base+"/_notifications", p.wrap(p.handleNotificationsClear))
}

// mountFormEndpoints mounts the endpoints that every form needs: live fields, option search,
// wizard steps, and uploads.
func (p *Panel) mountFormEndpoints(target *routing.Router, base string, wrap func(func(*web.Request) *web.Response) web.Handler) {
	target.Post(base+"/_schema/evaluate", wrap(p.handleSchemaEvaluate))
	target.Post(base+"/_schema/options", wrap(p.handleSchemaOptions))
	target.Post(base+"/_schema/validate-step", wrap(p.handleSchemaValidateStep))
	target.Post(base+"/_uploads/stage", wrap(p.handleUploadStage))
	target.Get(base+"/_uploads/preview/{token}", wrap(p.handleUploadPreview))
	target.Delete(base+"/_uploads/{token}", wrap(p.handleUploadDelete))
}

func (p *Panel) mountProfile(target *routing.Router, base string) {
	if p.profileOn {
		target.Get(base+"/profile", p.wrap(p.handleProfileShow))
		target.Put(base+"/profile", p.wrap(p.handleProfileUpdate))
		target.Put(base+"/profile/password", p.wrap(p.handleProfilePasswordUpdate))
	}
	if p.profileOn && p.mfaOn {
		target.Post(base+"/profile/mfa/setup", p.wrap(p.handleMFASetup))
		target.Post(base+"/profile/mfa/enable", p.wrap(p.handleMFAEnable))
		target.Post(base+"/profile/mfa/recovery-codes", p.wrap(p.handleMFARecoveryCodes))
		target.Delete(base+"/profile/mfa", p.wrap(p.handleMFADisable))
	}
	if provider, ok := p.tenant.(TenantProfileProvider); ok {
		target.Get(base+"/tenant-profile", p.wrap(p.handleTenantProfileShow(provider)))
		target.Put(base+"/tenant-profile", p.wrap(p.handleTenantProfileUpdate(provider)))
	}
}

func (p *Panel) mountPages(target *routing.Router, base string) {
	if p.pageMap[""] == nil {
		target.Get(base, p.wrap(p.handleDefaultDashboard))
	}
	for _, cluster := range p.clusters {
		target.Get(base+"/"+cluster.Slug, p.wrap(func(r *web.Request) *web.Response {
			return p.redirectToCluster(r, cluster)
		}))
	}
	for _, page := range p.pages {
		path := joinURL(base, pageCluster(page), pageSlug(page))
		target.Get(path, p.wrapPage(page, page.Handle))
		if form, ok := page.(FormPage); ok && hasFormRoute(page) {
			target.Post(path, p.wrapPage(page, form.HandleSubmit))
		}
	}
}

func hasFormRoute(page Page) bool {
	if custom, ok := page.(*CustomPageBuilder); ok {
		return custom.hasFormRoute()
	}
	form, ok := page.(FormPage)
	return ok && form.FormSchema() != nil
}

func (p *Panel) mountResource(target *routing.Router, base string, res RegisteredResource) {
	if parent := res.ParentSlug(); parent != "" {
		base = joinURL(base, res.Cluster(), parent, "{parent}", res.Slug())
	} else {
		base = joinURL(base, res.Cluster(), res.Slug())
	}
	if res.IsSingular() {
		target.Get(base, p.wrapResource(res, res.HandleView))
		target.Get(base+"/edit", p.wrapResource(res, res.HandleEdit))
		target.Put(base, p.wrapResource(res, res.HandleUpdate))
		return
	}
	target.Get(base, p.wrapResource(res, res.HandleIndex))
	target.Get(base+"/create", p.wrapResource(res, res.HandleCreate))
	target.Post(base, p.wrapResource(res, res.HandleStore))
	target.Get(base+"/{record}", p.wrapResource(res, res.HandleView))
	target.Get(base+"/{record}/edit", p.wrapResource(res, res.HandleEdit))
	target.Put(base+"/{record}", p.wrapResource(res, res.HandleUpdate))
	target.Delete(base+"/{record}", p.wrapResource(res, res.HandleDelete))
}

// RegisterChannels registers the private broadcast channels of the panel. A user can join
// the channels of the panel, of their tenants, and of themselves.
func (p *Panel) RegisterChannels(channels *routing.Channels) {
	prefix := "filago." + p.id
	if p.tenant != nil {
		prefix += ".tenant.{tenant}"
	}
	canJoin := func(r *web.Request) (PanelUser, bool) {
		user, ok := p.resolveUser(r)
		if !ok || !user.CanAccessPanel(r.Context(), p.id) {
			return nil, false
		}
		return user, p.tenant == nil || p.tenant.CanAccessTenant(r.Context(), user, r.PathValue("tenant"))
	}
	channels.PrivateRequest(prefix+".broadcast", func(r *web.Request) (bool, error) {
		_, ok := canJoin(r)
		return ok, nil
	})
	channels.PrivateRequest(prefix+".user.{user}", func(r *web.Request) (bool, error) {
		user, ok := canJoin(r)
		return ok && user.FilagoID() == r.PathValue("user"), nil
	})
}

// routeName returns the name of a route of this panel. The panel ID keeps the names of two
// panels in one application apart.
func (p *Panel) routeName(name string) string {
	return "filago." + p.id + "." + name
}

func hasRouteName(route *routing.Router, name string) bool {
	return slices.ContainsFunc(route.Routes(), func(r web.Route) bool { return r.Name == name })
}

// joinURL appends the segments that are not empty to base.
func joinURL(base string, segments ...string) string {
	for _, segment := range segments {
		if segment != "" {
			base += "/" + segment
		}
	}
	return base
}

func (p *Panel) canSignOut() bool { return p.loginOn || p.authProvider != nil }

func (p *Panel) tenantRegistrationURL() string { return p.path + "/tenants/new" }

// tenantDomainPattern returns the pattern of the hosts of the tenants, or an empty string when
// the path of a URL names the tenant.
func (p *Panel) tenantDomainPattern() string {
	if provider, ok := p.tenant.(SubdomainTenantProvider); ok {
		return provider.TenantDomainPattern()
	}
	return ""
}

// basePrefix returns the path of the routes of a tenant.
func (p *Panel) basePrefix() string {
	if p.tenant == nil || p.tenantDomainPattern() != "" {
		return p.path
	}
	return fmt.Sprintf("%s/{%s}", p.path, p.tenant.SlugParam())
}

// activeBaseURL returns the path of the panel for tenant, which can be nil.
func (p *Panel) activeBaseURL(tenant Tenant) string {
	if tenant == nil || p.tenantDomainPattern() != "" {
		return p.path
	}
	return p.path + "/" + url.PathEscape(tenant.TenantSlug())
}

// tenantURL returns the URL of the panel for tenant, which is on another host when each
// tenant has a subdomain.
func (p *Panel) tenantURL(r *web.Request, tenant Tenant) string {
	pattern := p.tenantDomainPattern()
	if pattern == "" {
		return p.activeBaseURL(tenant)
	}
	labels := strings.Split(pattern, ".")
	for i, label := range labels {
		if strings.HasPrefix(label, "{") {
			labels[i] = tenant.TenantSlug()
		}
	}
	host := strings.Join(labels, ".")
	if _, port, err := net.SplitHostPort(r.Host); err == nil {
		host = net.JoinHostPort(host, port)
	}
	scheme := "http"
	if r.IsSecure() {
		scheme = "https"
	}
	return scheme + "://" + host + p.path
}

// onTenantHost reports whether r is for the host of a tenant.
func (p *Panel) onTenantHost(r *web.Request) bool {
	pattern := p.tenantDomainPattern()
	if pattern == "" {
		return false
	}
	return slices.EqualFunc(strings.Split(pattern, "."), strings.Split(r.Hostname(), "."), func(label, value string) bool {
		return strings.HasPrefix(label, "{") || strings.EqualFold(label, value)
	})
}

// resourceBaseURL returns the URL of the index page of res. For a nested resource, ctx holds
// the parent record.
func (p *Panel) resourceBaseURL(ctx context.Context, res RegisteredResource) string {
	tenant, _ := CurrentTenant(ctx)
	base := joinURL(p.activeBaseURL(tenant), res.Cluster())
	if parent := res.ParentSlug(); parent != "" {
		base += "/" + parent + "/" + url.PathEscape(CurrentParentKey(ctx))
	}
	return base + "/" + res.Slug()
}

// recordURL returns the URL of the page that shows a record of res.
func (p *Panel) recordURL(ctx context.Context, res RegisteredResource, key string) string {
	if res.IsSingular() {
		return p.resourceBaseURL(ctx, res)
	}
	return p.resourceBaseURL(ctx, res) + "/" + url.PathEscape(key)
}
