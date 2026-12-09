package filago

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// RegisterRoutes boots and freezes the Panel, then mounts all Panel, Auth, Tenancy,
// Profile, Sub-Protocol, Cluster, Page, and Resource routes onto a Laravel Go *routing.Router.
func (p *Panel) RegisterRoutes(route *routing.Router) error {
	if err := p.Boot(); err != nil {
		return err
	}

	authTarget := route
	if p.domain != "" {
		authTarget = authTarget.Domain(p.domain)
	}
	target := authTarget
	if stp, ok := p.tenant.(SubdomainTenantProvider); ok && stp.TenantDomainPattern() != "" {
		target = route.Domain(stp.TenantDomainPattern())
	}

	// 0. Panel auth, registration, password reset, email verification, MFA & tenant registration routes.
	if p.loginOn {
		authTarget.Get(p.path+"/login", p.handleAuthPage("login"))
		authTarget.Post(p.path+"/login", p.handleLoginSubmit)
	}
	if p.loginOn || p.authProvider != nil {
		authTarget.Post(p.path+"/logout", p.handleLogout)
	}
	if p.registrationOn {
		authTarget.Get(p.path+"/register", p.handleAuthPage("register"))
		authTarget.Post(p.path+"/register", p.handleRegisterSubmit)
	}
	if p.passwordResetOn {
		authTarget.Get(p.path+"/password-reset", p.handleAuthPage("password_reset"))
		authTarget.Post(p.path+"/password-reset", p.handlePasswordResetRequest)
		authTarget.Get(p.path+"/password-reset/{token}", p.handleAuthPage("password_reset_confirm"))
		authTarget.Post(p.path+"/password-reset/{token}", p.handlePasswordResetSubmit)
	}
	if p.emailVerificationOn {
		authTarget.Get(p.path+"/email/verify", p.handleAuthPage("email_verify"))
		authTarget.Post(p.path+"/email/verification-notification", p.handleEmailVerifyResend)
		authTarget.Get(p.path+"/email/verify/{id}/{hash}", p.handleEmailVerifyConfirm)
	}
	if p.mfaOn {
		authTarget.Get(p.path+"/mfa", p.handleAuthPage("mfa"))
		authTarget.Post(p.path+"/mfa", p.handleMFAChallengeSubmit)
		authTarget.Post(p.path+"/mfa/setup", p.wrapPreMFA(p.handleProfileMFASetup))
		authTarget.Post(p.path+"/mfa/enable", p.wrapPreMFA(p.handleProfileMFAEnable))
		authTarget.Post(p.path+"/mfa/email-otp/send", p.wrapPreMFA(p.handleMFAEmailOTPSend))
	}
	if tr, ok := p.tenant.(TenantRegistrar); ok {
		authTarget.Get(p.path+"/tenants/new", p.wrapAuthenticated(p.handleTenantRegistrationPage(tr)))
		authTarget.Post(p.path+"/tenants/new", p.wrapAuthenticated(p.handleTenantRegistrationStore(tr)))
	}

	base := p.basePrefix()

	// 1. Sub-protocol endpoints (all enforce Auth + Tenant + HMAC ContextSigner).
	if p.searchOn {
		target.Get(base+"/_search", p.wrap(p.handleGlobalSearch))
	}
	target.Post(base+"/_schema/evaluate", p.wrap(p.handleSchemaEvaluate))
	target.Get(base+"/_schema/options", p.wrap(p.handleSchemaOptions))
	target.Post(base+"/_schema/validate-step", p.wrap(p.handleSchemaValidateStep))
	target.Patch(base+"/_table/cell", p.wrap(p.handleTableCellMutation))
	target.Post(base+"/_table/reorder", p.wrap(p.handleTableReorder))
	target.Get(base+"/_relation/table", p.wrap(p.handleRelationTable))
	target.Post(base+"/_action/mount", p.wrap(p.handleActionMount))
	target.Post(base+"/_action/submit", p.wrap(p.handleActionSubmit))
	target.Post(base+"/_uploads/stage", p.wrap(p.handleUploadStage))
	target.Get(base+"/_uploads/preview/{token}", p.wrap(p.handleUploadPreview))
	target.Delete(base+"/_uploads/{token}", p.wrap(p.handleUploadDelete))
	target.Delete(base+"/_uploads/stage/{token}", p.wrap(p.handleUploadDelete))
	target.Get(base+"/_exports/download", p.wrap(p.handleExportDownload))
	target.Get(base+"/_imports/failed", p.wrap(p.handleImportFailed))
	target.Get(base+"/_imports/{id}/failed-rows", p.wrap(p.handleImportFailed))
	target.Get(base+"/_notifications", p.wrap(p.handleNotificationsIndex))
	target.Post(base+"/_notifications/read", p.wrap(p.handleNotificationsRead))
	target.Delete(base+"/_notifications/{id}", p.wrap(p.handleNotificationDelete))
	target.Delete(base+"/_notifications", p.wrap(p.handleNotificationsClear))

	// 1b. Profile & Tenant Profile routes.
	if p.profileOn {
		target.Get(base+"/profile", p.wrap(p.handleProfileShow))
		target.Put(base+"/profile", p.wrap(p.handleProfileUpdate))
		target.Put(base+"/profile/password", p.wrap(p.handleProfilePasswordUpdate))
		target.Post(base+"/profile/mfa", p.wrap(p.handleProfileMFAAction))
		target.Post(base+"/profile/mfa/setup", p.wrap(p.handleProfileMFASetup))
		target.Post(base+"/profile/mfa/enable", p.wrap(p.handleProfileMFAEnable))
		target.Delete(base+"/profile/mfa", p.wrap(p.handleProfileMFADisable))
		target.Post(base+"/profile/mfa/recovery-codes", p.wrap(p.handleProfileMFARecoveryCodes))
	}
	if tpp, ok := p.tenant.(TenantProfileProvider); ok {
		target.Get(base+"/tenant-profile", p.wrap(p.handleTenantProfileShow(tpp)))
		target.Put(base+"/tenant-profile", p.wrap(p.handleTenantProfileUpdate(tpp)))
	}

	// 2. Panel root dashboard
	if rootPage, ok := p.pageMap[""]; ok {
		rp := rootPage
		target.Get(base, p.wrap(func(r *web.Request) *web.Response {
			user, _ := CurrentUser(r.Context())
			if !rp.CanAccess(r.Context(), user) {
				return web.Abort(http.StatusForbidden)
			}
			return rp.Handle(r)
		}))
		if shouldMountPagePost(rp) {
			fp := rp.(FormPage)
			target.Post(base, p.wrap(func(r *web.Request) *web.Response {
				user, _ := CurrentUser(r.Context())
				if !rp.CanAccess(r.Context(), user) {
					return web.Abort(http.StatusForbidden)
				}
				return fp.HandleSubmit(r)
			}))
		}
	} else {
		target.Get(base, p.wrap(p.handleDefaultDashboard))
	}

	// 2b. Cluster landing pages redirect to the first authorized cluster item.
	for _, cluster := range p.clusters {
		slug := strings.Trim(cluster.Slug, "/")
		if slug == "" {
			continue
		}
		c := cluster
		target.Get(base+"/"+slug, p.wrap(func(r *web.Request) *web.Response {
			return p.redirectToCluster(r, c)
		}))
	}

	// 3. Custom Pages (deterministic registration order)
	for _, page := range p.pages {
		slug := strings.Trim(page.Slug(), "/")
		if slug == "" {
			continue
		}
		pg := page
		pagePath := base + "/" + slug
		if cp, ok := pg.(ClusteredPage); ok && cp.Cluster() != "" {
			pagePath = base + "/" + cp.Cluster() + "/" + slug
		}
		target.Get(pagePath, p.wrap(func(r *web.Request) *web.Response {
			user, _ := CurrentUser(r.Context())
			if !pg.CanAccess(r.Context(), user) {
				return web.Abort(http.StatusForbidden)
			}
			return pg.Handle(r)
		}))
		if shouldMountPagePost(pg) {
			fp := pg.(FormPage)
			target.Post(pagePath, p.wrap(func(r *web.Request) *web.Response {
				user, _ := CurrentUser(r.Context())
				if !pg.CanAccess(r.Context(), user) {
					return web.Abort(http.StatusForbidden)
				}
				return fp.HandleSubmit(r)
			}))
		}
	}

	// 4. Registered Resources (Singular, Nested, Clustered, and Standard CRUD)
	for _, res := range p.resources {
		r := res
		resBase := p.resourceRoutePrefix(base, r)
		handler := p.resourceHandler(r)

		if r.IsSingular() {
			target.Get(resBase, handler(r.HandleView))
			target.Get(resBase+"/edit", handler(r.HandleEdit))
			target.Put(resBase, handler(r.HandleUpdate))
			continue
		}

		target.Get(resBase, handler(r.HandleIndex))
		target.Get(resBase+"/create", handler(r.HandleCreate))
		target.Post(resBase, handler(r.HandleStore))
		target.Get(resBase+"/{record}", handler(r.HandleView))
		target.Get(resBase+"/{record}/edit", handler(r.HandleEdit))
		target.Put(resBase+"/{record}", handler(r.HandleUpdate))
		target.Delete(resBase+"/{record}", handler(r.HandleDelete))
	}

	return nil
}

func shouldMountPagePost(pg Page) bool {
	if cpb, ok := pg.(*CustomPageBuilder); ok {
		return cpb.hasFormRoute()
	}
	if fp, ok := pg.(FormPage); ok {
		return fp.FormSchema() != nil
	}
	return false
}

// RegisterChannels registers private Reverb broadcast channel authorizers on a Laravel Go
// *routing.Channels instance, strictly enforcing panel access and tenant isolation.
func (p *Panel) RegisterChannels(channels *routing.Channels) {
	if p.tenant != nil {
		channels.PrivateRequest(
			fmt.Sprintf("filago.%s.tenant.{tenant}.broadcast", p.id),
			func(r *web.Request) (bool, error) {
				user, ok := p.resolveUser(r)
				if !ok || !user.CanAccessPanel(r.Context(), p.id) {
					return false, nil
				}
				return p.tenant.CanAccessTenant(r.Context(), user, r.PathValue("tenant")), nil
			},
		)

		channels.PrivateRequest(
			fmt.Sprintf("filago.%s.tenant.{tenant}.user.{user}", p.id),
			func(r *web.Request) (bool, error) {
				user, ok := p.resolveUser(r)
				if !ok || user.FilagoID() != r.PathValue("user") || !user.CanAccessPanel(r.Context(), p.id) {
					return false, nil
				}
				return p.tenant.CanAccessTenant(r.Context(), user, r.PathValue("tenant")), nil
			},
		)
		return
	}

	channels.PrivateRequest(
		fmt.Sprintf("filago.%s.broadcast", p.id),
		func(r *web.Request) (bool, error) {
			user, ok := p.resolveUser(r)
			return ok && user.CanAccessPanel(r.Context(), p.id), nil
		},
	)
	channels.PrivateRequest(
		fmt.Sprintf("filago.%s.user.{user}", p.id),
		func(r *web.Request) (bool, error) {
			user, ok := p.resolveUser(r)
			return ok && user.FilagoID() == r.PathValue("user") && user.CanAccessPanel(r.Context(), p.id), nil
		},
	)
}

func (p *Panel) isSubdomainTenanted() bool {
	if p.tenant == nil {
		return false
	}
	stp, ok := p.tenant.(SubdomainTenantProvider)
	return ok && stp.TenantDomainPattern() != ""
}

func (p *Panel) basePrefix() string {
	if p.tenant != nil && !p.isSubdomainTenanted() {
		return fmt.Sprintf("%s/{%s}", p.path, p.tenant.SlugParam())
	}
	return p.path
}

func (p *Panel) activeBaseURL(tenant Tenant) string {
	if tenant != nil && !p.isSubdomainTenanted() {
		return p.path + "/" + tenant.TenantSlug()
	}
	return p.path
}

func (p *Panel) resourceRoutePrefix(base string, r RegisteredResource) string {
	prefix := base
	if r.Cluster() != "" {
		prefix += "/" + r.Cluster()
	}
	if parent := r.ParentSlug(); parent != "" {
		prefix += "/" + parent + "/{parent}"
	}
	return prefix + "/" + strings.Trim(r.Slug(), "/")
}

// resourceHandler wraps a resource handler and, for nested resources, resolves
// and authorizes the parent record before scoping the request to it.
func (p *Panel) resourceHandler(child RegisteredResource) func(func(*web.Request) *web.Response) web.Handler {
	return func(next func(*web.Request) *web.Response) web.Handler {
		if child.ParentSlug() == "" {
			return p.wrap(next)
		}
		return p.wrap(func(r *web.Request) *web.Response {
			parent, ok := p.resourceMap[strings.Trim(child.ParentSlug(), "/")]
			if !ok {
				return web.Abort(http.StatusNotFound)
			}
			parentKey := r.PathValue("parent")
			if parentKey == "" {
				return web.Abort(http.StatusNotFound)
			}
			user, _ := CurrentUser(r.Context())
			if !parent.CanAccess(r.Context(), user, "view", parentKey) {
				return web.Abort(http.StatusForbidden)
			}
			return next(withParentKey(r, parentKey))
		})
	}
}

func (p *Panel) resourceBaseURL(ctx context.Context, r RegisteredResource) string {
	tenant, _ := CurrentTenant(ctx)
	base := p.activeBaseURL(tenant)
	if r.Cluster() != "" {
		base += "/" + r.Cluster()
	}
	if parent := strings.Trim(r.ParentSlug(), "/"); parent != "" {
		base += "/" + parent + "/" + CurrentParentKey(ctx)
	}
	return base + "/" + strings.Trim(r.Slug(), "/")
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

func (p *Panel) sessionIDForRequest(r *web.Request) string {
	if r.HasSession() {
		if id := r.Session().ID(); id != "" {
			return id
		}
	}
	return ""
}

func (p *Panel) wantsBrowserRedirect(r *web.Request) bool {
	return !r.ExpectsJSON() && r.Header.Get("X-Inertia") == ""
}

func (p *Panel) authenticateRequestBase(r *web.Request) (PanelUser, *web.Response) {
	user, ok := p.resolveUser(r)
	if !ok {
		if p.loginOn && p.authProvider != nil && p.wantsBrowserRedirect(r) {
			return nil, web.Redirect(p.path + "/login")
		}
		return nil, web.Abort(http.StatusUnauthorized)
	}
	if !user.CanAccessPanel(r.Context(), p.id) {
		return nil, web.Abort(http.StatusForbidden)
	}
	if p.emailVerificationOn && p.authProvider != nil && !p.authProvider.IsEmailVerified(r.Context(), user) {
		if p.wantsBrowserRedirect(r) {
			return nil, web.Redirect(p.path + "/email/verify")
		}
		return nil, web.JSON(map[string]any{
			"wire_version": wire.Version,
			"error":        ErrEmailNotVerified.Error(),
			"redirect_url": p.path + "/email/verify",
		}).WithStatus(http.StatusForbidden)
	}
	return user, nil
}

func (p *Panel) authenticateRequest(r *web.Request) (PanelUser, *web.Response) {
	user, abortResp := p.authenticateRequestBase(r)
	if abortResp != nil {
		return nil, abortResp
	}
	if p.mfaOn && p.authProvider != nil {
		status, err := p.authProvider.MFAStatus(r.Context(), user)
		if err != nil {
			// Fail closed: never bypass MFA if MFA store lookup fails.
			return nil, web.Abort(http.StatusServiceUnavailable)
		}
		if status.Enabled || status.Required {
			if !p.isSessionMFAVerified(r, user.FilagoID()) {
				if p.wantsBrowserRedirect(r) {
					return nil, web.Redirect(p.path + "/mfa")
				}
				body := map[string]any{
					"wire_version": wire.Version,
					"error":        ErrMFARequired.Error(),
					"redirect_url": p.path + "/mfa",
				}
				if status.Required && !status.Enabled {
					body["mfa_enrollment_required"] = true
				}
				return nil, web.JSON(body).WithStatus(http.StatusForbidden)
			}
		}
	}
	return user, nil
}

// wrapPreMFA enforces authentication, panel access, and email verification without
// requiring an already-verified MFA session (used for MFA enrollment and Email OTP send).
func (p *Panel) wrapPreMFA(handler func(*web.Request) *web.Response) web.Handler {
	core := func(r *web.Request) *web.Response {
		user, abortResp := p.authenticateRequestBase(r)
		if abortResp != nil {
			return abortResp
		}
		sessionID := p.sessionIDForRequest(r)
		r = withRequestContext(r, p, user, nil, sessionID)
		return handler(r)
	}
	wrapped := core
	for i := len(p.middleware) - 1; i >= 0; i-- {
		wrapped = p.middleware[i](wrapped)
	}
	return wrapped
}

// wrapAuthenticated enforces user authentication, panel access, email verification,
// and MFA without requiring a resolved tenant (used for {path}/tenants/new).
func (p *Panel) wrapAuthenticated(handler func(*web.Request) *web.Response) web.Handler {
	core := func(r *web.Request) *web.Response {
		user, abortResp := p.authenticateRequest(r)
		if abortResp != nil {
			return abortResp
		}
		sessionID := p.sessionIDForRequest(r)
		r = withRequestContext(r, p, user, nil, sessionID)
		shareFilagoPropsSafely(r, p.buildSharedProps(r, user, nil))
		return handler(r)
	}
	wrapped := core
	for i := len(p.middleware) - 1; i >= 0; i-- {
		wrapped = p.middleware[i](wrapped)
	}
	return wrapped
}

func (p *Panel) wrap(handler func(*web.Request) *web.Response) web.Handler {
	core := func(r *web.Request) *web.Response {
		user, abortResp := p.authenticateRequest(r)
		if abortResp != nil {
			return abortResp
		}

		var activeTenant Tenant
		if p.tenant != nil {
			t, err := p.tenant.ResolveTenant(r)
			if err != nil || t == nil || !p.tenant.CanAccessTenant(r.Context(), user, t.TenantID()) {
				return web.Abort(http.StatusForbidden)
			}
			activeTenant = t
			if bp, ok := p.tenant.(TenantBillingProvider); ok {
				if resp := bp.EnsureSubscribed(r, activeTenant); resp != nil {
					return resp
				}
			}
		}

		sessionID := p.sessionIDForRequest(r)
		r = withRequestContext(r, p, user, activeTenant, sessionID)
		if parentKey := r.PathValue("parent"); parentKey != "" {
			r = withParentKey(r, parentKey)
		}

		// Share panel props whenever Inertia middleware is active on the request.
		shareFilagoPropsSafely(r, p.buildSharedProps(r, user, activeTenant))
		return handler(r)
	}

	wrapped := core
	for i := len(p.middleware) - 1; i >= 0; i-- {
		wrapped = p.middleware[i](wrapped)
	}
	return wrapped
}

// shareFilagoPropsSafely calls inertia.Share only when Inertia middleware is active
// (JSON-only sub-protocol tests or custom bare routers will not panic).
func shareFilagoPropsSafely(r *web.Request, props wire.SharedProps) {
	defer func() {
		_ = recover()
	}()
	inertia.Share(r, "filago", props)
}

func (p *Panel) buildSharedProps(r *web.Request, user PanelUser, tenant Tenant) wire.SharedProps {
	baseURL := p.activeBaseURL(tenant)
	tenantID := ""
	var tenantSummary *wire.TenantSummary
	var userTenants []wire.TenantSummary

	if tenant != nil {
		tenantID = tenant.TenantID()
		tenantSummary = &wire.TenantSummary{
			ID:   tenant.TenantID(),
			Slug: tenant.TenantSlug(),
			Name: tenant.TenantName(),
		}
		if list, err := p.tenant.UserTenants(r.Context(), user); err == nil {
			for _, t := range list {
				userTenants = append(userTenants, wire.TenantSummary{
					ID: t.TenantID(), Slug: t.TenantSlug(), Name: t.TenantName(),
				})
			}
		}
	}

	reverbCfg := wire.ReverbConfig{
		UserChannel:  notify.UserChannel(p.id, tenantID, user.FilagoID()),
		PanelChannel: notify.PanelChannel(p.id, tenantID),
	}

	hooks := make(map[string][]wire.RenderHookEntry, len(p.renderHooks))
	for slot, fns := range p.renderHooks {
		for _, fn := range fns {
			if entry, ok := fn(r.Context()); ok {
				hooks[slot] = append(hooks[slot], entry)
			}
		}
	}

	searchURL := ""
	if p.searchOn {
		searchURL = baseURL + "/_search"
	}

	unreadCount := 0
	if p.databaseNotifications && hasDatabase(r.Context()) {
		if count, err := notify.CountUnread(r.Context(), user.FilagoID(), tenantID); err == nil {
			unreadCount = count
		}
	}

	authProps := wire.AuthProps{
		User: &wire.UserSummary{
			ID:        user.FilagoID(),
			Name:      user.FilagoName(),
			AvatarURL: user.FilagoAvatarURL(),
		},
		Tenant:     tenantSummary,
		Tenants:    userTenants,
		TenantMenu: p.tenantMenuItems,
	}
	if _, ok := p.tenant.(TenantRegistrar); ok {
		authProps.TenantRegistrationURL = p.path + "/tenants/new"
	}
	if tenant != nil {
		if _, ok := p.tenant.(TenantProfileProvider); ok {
			authProps.TenantProfileURL = baseURL + "/tenant-profile"
		}
		if bp, ok := p.tenant.(TenantBillingProvider); ok {
			authProps.TenantBillingURL = bp.BillingURL(r.Context(), tenant)
		}
	}
	if p.profileOn {
		authProps.ProfileURL = baseURL + "/profile"
	}
	if p.loginOn || p.authProvider != nil {
		authProps.LogoutURL = p.path + "/logout"
	}

	nav := p.buildNavigation(r, user, baseURL)
	if nav == nil {
		nav = []wire.NavGroup{}
	}

	return wire.SharedProps{
		WireVersion: wire.Version,
		Panel: wire.PanelConfig{
			ID:                        p.id,
			Path:                      p.path,
			BrandName:                 p.brandName,
			BrandLogo:                 p.brandLogo,
			DarkModeBrandLogo:         p.darkModeBrandLogo,
			BrandLogoHeight:           p.brandLogoHeight,
			Favicon:                   p.favicon,
			Font:                      p.font,
			MaxContentWidth:           p.maxContentWidth,
			ViteTheme:                 p.viteTheme,
			Locale:                    p.locale,
			Dir:                       p.dir,
			DarkMode:                  p.darkMode,
			Colors:                    p.colors,
			Layout:                    p.layout,
			SubNavigationPosition:     p.subNavigationPosition,
			UnsavedChangesAlerts:      p.unsavedChangesAlerts,
			DatabaseNotifications:     p.databaseNotifications,
			NotificationsPollInterval: p.notificationsPollInterval,
			UnreadNotificationsCount:  unreadCount,
			GlobalSearchURL:           searchURL,
			GlobalSearchKeyBindings:   p.globalSearchKeyBindings,
			UploadStageURL:            baseURL + "/_uploads/stage",
			AuthURLs:                  p.authURLConfig(baseURL),
			Translations:              p.uiTranslations(),
			Reverb:                    reverbCfg,
		},
		Auth:               authProps,
		Navigation:         nav,
		SubNavigation:      p.buildSubNavigation(r, user, baseURL),
		UserMenu:           p.userMenuItems,
		Breadcrumbs:        p.buildBreadcrumbs(r, baseURL),
		Cluster:            p.buildActiveCluster(r, user, baseURL),
		RenderHooks:        hooks,
		FlashNotifications: notify.FlashNotifications(r),
	}
}

func (p *Panel) buildNavigation(r *web.Request, user PanelUser, baseURL string) []wire.NavGroup {
	grouped := make(map[string][]wire.NavItem)
	currentPath := strings.TrimSuffix(r.URL.Path, "/")

	// Clusters render as a single top-level navigation entry linking to their first item.
	seenClusters := make(map[string]bool)
	for _, c := range p.clusters {
		slug := strings.Trim(c.Slug, "/")
		clusterURL := baseURL + "/" + slug
		item := wire.NavItem{
			Label:  c.Title,
			URL:    clusterURL,
			Icon:   c.Icon,
			Group:  c.Group,
			Sort:   c.Sort,
			Active: strings.HasPrefix(currentPath, clusterURL),
		}
		grouped[item.Group] = append(grouped[item.Group], item)
		seenClusters[slug] = true
	}

	hasDashboardPage := false
	for _, page := range p.pages {
		if !page.CanAccess(r.Context(), user) {
			continue
		}
		if strings.Trim(page.Slug(), "/") == "" {
			hasDashboardPage = true
		}
		if cp, ok := page.(ClusteredPage); ok && seenClusters[cp.Cluster()] {
			continue
		}
		item := page.Navigation(r.Context(), baseURL)
		item.Active = strings.TrimSuffix(item.URL, "/") == currentPath
		grouped[item.Group] = append(grouped[item.Group], item)
	}
	if !hasDashboardPage {
		grouped[""] = append(grouped[""], wire.NavItem{
			Label:  "Dashboard",
			URL:    baseURL,
			Icon:   "heroicon-o-home",
			Sort:   -1000,
			Active: currentPath == strings.TrimSuffix(baseURL, "/"),
		})
	}

	for _, res := range p.resources {
		if res.ParentSlug() != "" {
			continue // Nested resources are navigated from their parent record.
		}
		if seenClusters[res.Cluster()] {
			continue // Clustered resources appear in the secondary Cluster sub-nav.
		}
		if !res.CanAccess(r.Context(), user, "viewAny", "") {
			continue
		}
		item := res.Navigation(r.Context(), baseURL)
		item.Active = strings.HasPrefix(currentPath, strings.TrimSuffix(item.URL, "/"))
		grouped[item.Group] = append(grouped[item.Group], item)
	}

	for _, rawItem := range p.navigationItems {
		item := rawItem
		if !item.External && item.URL != "" {
			item.Active = strings.TrimSuffix(item.URL, "/") == currentPath
		}
		grouped[item.Group] = append(grouped[item.Group], item)
	}

	type sortableGroup struct {
		group wire.NavGroup
		sort  int
		has   bool
	}
	sortable := make([]sortableGroup, 0, len(grouped))
	for name, items := range grouped {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Sort < items[j].Sort })
		ng := wire.NavGroup{
			Group:       name,
			Collapsible: name != "",
			Items:       items,
		}
		sg := sortableGroup{group: ng}
		if cfg, ok := p.navigationGroups[name]; ok {
			sg.group.Icon = cfg.Icon
			sg.group.Collapsible = cfg.Collapsible
			sg.group.Collapsed = cfg.Collapsed
			sg.sort = cfg.Sort
			sg.has = true
		}
		sortable = append(sortable, sg)
	}
	sort.SliceStable(sortable, func(i, j int) bool {
		if sortable[i].sort != sortable[j].sort {
			return sortable[i].sort < sortable[j].sort
		}
		return sortable[i].group.Group < sortable[j].group.Group
	})

	groups := make([]wire.NavGroup, 0, len(sortable))
	for _, sg := range sortable {
		groups = append(groups, sg.group)
	}
	return groups
}

func (p *Panel) matchResourceForPath(r *web.Request, baseURL string) (res RegisteredResource, parentRes RegisteredResource, parentKey string, recordKey string) {
	currentPath := strings.TrimSuffix(r.URL.Path, "/")
	pKey := r.PathValue("parent")
	recKey := r.PathValue("record")

	// Check nested resources first when a parent path parameter is present.
	if pKey != "" {
		for _, candidate := range p.resources {
			if candidate.ParentSlug() == "" {
				continue
			}
			prefix := baseURL
			if candidate.Cluster() != "" {
				prefix += "/" + candidate.Cluster()
			}
			prefix += "/" + strings.Trim(candidate.ParentSlug(), "/") + "/" + pKey + "/" + strings.Trim(candidate.Slug(), "/")
			if currentPath == prefix || strings.HasPrefix(currentPath, prefix+"/") {
				return candidate, p.resourceMap[strings.Trim(candidate.ParentSlug(), "/")], pKey, recKey
			}
		}
	}

	var bestLen int
	for _, candidate := range p.resources {
		if candidate.ParentSlug() != "" {
			continue
		}
		url := strings.TrimSuffix(candidate.Navigation(r.Context(), baseURL).URL, "/")
		if url != "" && (currentPath == url || strings.HasPrefix(currentPath, url+"/")) && len(url) > bestLen {
			bestLen = len(url)
			res = candidate
		}
	}
	if res != nil {
		return res, nil, "", recKey
	}
	return nil, nil, "", ""
}

func (p *Panel) buildSubNavigation(r *web.Request, user PanelUser, baseURL string) []wire.NavItem {
	currentPath := strings.TrimSuffix(r.URL.Path, "/")
	res, parentRes, parentKey, recordKey := p.matchResourceForPath(r, baseURL)

	var targetRes RegisteredResource
	var targetKey string
	var targetURL string

	switch {
	case parentRes != nil && parentKey != "":
		targetRes = parentRes
		targetKey = parentKey
		targetURL = strings.TrimSuffix(parentRes.Navigation(r.Context(), baseURL).URL, "/") + "/" + parentKey
	case res != nil && res.IsSingular():
		targetRes = res
		targetKey = "singleton"
		targetURL = strings.TrimSuffix(res.Navigation(r.Context(), baseURL).URL, "/")
	case res != nil && recordKey != "":
		targetRes = res
		targetKey = recordKey
		targetURL = strings.TrimSuffix(res.Navigation(r.Context(), baseURL).URL, "/") + "/" + recordKey
	default:
		return nil
	}

	if rnp, ok := targetRes.(RecordNavigationProvider); ok {
		if custom, hasCustom := rnp.RecordSubNavigationByKey(r.Context(), targetKey, targetURL); hasCustom {
			for i := range custom {
				u := strings.TrimSuffix(custom[i].URL, "/")
				if u != "" {
					custom[i].Active = currentPath == u || (u != targetURL && strings.HasPrefix(currentPath, u+"/"))
				}
			}
			return custom
		}
	}

	var items []wire.NavItem
	if targetRes.IsSingular() || targetRes.CanAccess(r.Context(), user, "view", targetKey) {
		items = append(items, wire.NavItem{
			Label:  "View",
			URL:    targetURL,
			Icon:   "heroicon-o-eye",
			Active: currentPath == targetURL,
		})
	}
	editURL := targetURL + "/edit"
	if targetRes.IsSingular() || targetRes.CanAccess(r.Context(), user, "update", targetKey) {
		items = append(items, wire.NavItem{
			Label:  "Edit",
			URL:    editURL,
			Icon:   "heroicon-o-pencil-square",
			Active: currentPath == editURL,
		})
	}

	for _, child := range p.resources {
		if strings.Trim(child.ParentSlug(), "/") != strings.Trim(targetRes.Slug(), "/") {
			continue
		}
		if !child.CanAccess(r.Context(), user, "viewAny", "") {
			continue
		}
		childNav := child.Navigation(r.Context(), baseURL)
		childURL := targetURL + "/" + strings.Trim(child.Slug(), "/")
		items = append(items, wire.NavItem{
			Label:  childNav.Label,
			URL:    childURL,
			Icon:   childNav.Icon,
			Active: currentPath == childURL || strings.HasPrefix(currentPath, childURL+"/"),
		})
	}

	if len(items) == 0 {
		return nil
	}
	return items
}

func (p *Panel) buildBreadcrumbs(r *web.Request, baseURL string) []wire.Breadcrumb {
	currentPath := strings.TrimSuffix(r.URL.Path, "/")
	crumbs := []wire.Breadcrumb{{Label: p.brandName, URL: baseURL}}

	// 1. Check matched resource (including nested resources and clustered resources).
	res, parentRes, parentKey, recordKey := p.matchResourceForPath(r, baseURL)
	if res != nil {
		clusterSlug := res.Cluster()
		if clusterSlug == "" && parentRes != nil {
			clusterSlug = parentRes.Cluster()
		}
		if clusterSlug != "" {
			if c, ok := p.clusterMap[strings.Trim(clusterSlug, "/")]; ok {
				crumbs = append(crumbs, wire.Breadcrumb{
					Label: c.Title,
					URL:   baseURL + "/" + strings.Trim(c.Slug, "/"),
				})
			}
		}

		// Nested resource chain: Parent Resource -> Parent Record -> Child Resource -> Child Record/Action.
		if parentRes != nil && parentKey != "" {
			parentNav := parentRes.Navigation(r.Context(), baseURL)
			parentBaseURL := strings.TrimSuffix(parentNav.URL, "/")
			crumbs = append(crumbs, wire.Breadcrumb{Label: parentNav.Label, URL: parentBaseURL})

			parentTitle := parentKey
			if rnp, ok := parentRes.(RecordNavigationProvider); ok {
				if t := rnp.RecordTitleByKey(r.Context(), parentKey); t != "" {
					parentTitle = t
				}
			}
			parentRecordURL := parentBaseURL + "/" + parentKey
			crumbs = append(crumbs, wire.Breadcrumb{Label: parentTitle, URL: parentRecordURL})

			childNav := res.Navigation(r.Context(), baseURL)
			childBaseURL := parentRecordURL + "/" + strings.Trim(res.Slug(), "/")
			if currentPath == childBaseURL {
				crumbs = append(crumbs, wire.Breadcrumb{Label: childNav.Label})
				return crumbs
			}
			crumbs = append(crumbs, wire.Breadcrumb{Label: childNav.Label, URL: childBaseURL})
			return p.appendRecordCrumbs(r, crumbs, res, childBaseURL, currentPath, recordKey)
		}

		resNav := res.Navigation(r.Context(), baseURL)
		resURL := strings.TrimSuffix(resNav.URL, "/")
		if currentPath == resURL {
			crumbs = append(crumbs, wire.Breadcrumb{Label: resNav.Label})
			return crumbs
		}
		crumbs = append(crumbs, wire.Breadcrumb{Label: resNav.Label, URL: resURL})
		return p.appendRecordCrumbs(r, crumbs, res, resURL, currentPath, recordKey)
	}

	// 2. Check custom pages (including clustered pages).
	var bestPage Page
	var bestURL, bestLabel string
	for _, page := range p.pages {
		item := page.Navigation(r.Context(), baseURL)
		url := strings.TrimSuffix(item.URL, "/")
		if url != "" && (currentPath == url || strings.HasPrefix(currentPath, url+"/")) && len(url) > len(bestURL) {
			bestPage = page
			bestURL, bestLabel = url, item.Label
		}
	}
	if bestPage != nil {
		if cp, ok := bestPage.(ClusteredPage); ok && cp.Cluster() != "" {
			if c, exists := p.clusterMap[strings.Trim(cp.Cluster(), "/")]; exists {
				crumbs = append(crumbs, wire.Breadcrumb{
					Label: c.Title,
					URL:   baseURL + "/" + strings.Trim(c.Slug, "/"),
				})
			}
		}
		if bestURL == currentPath {
			crumbs = append(crumbs, wire.Breadcrumb{Label: bestLabel})
		} else {
			crumbs = append(crumbs, wire.Breadcrumb{Label: bestLabel, URL: bestURL})
		}
	}

	if len(crumbs) < 2 {
		return nil
	}
	return crumbs
}

func (p *Panel) appendRecordCrumbs(r *web.Request, crumbs []wire.Breadcrumb, res RegisteredResource, resURL, currentPath, recordKey string) []wire.Breadcrumb {
	suffix := strings.TrimPrefix(currentPath, resURL)
	switch {
	case suffix == "/create":
		return append(crumbs, wire.Breadcrumb{Label: "Create"})
	case strings.HasSuffix(suffix, "/edit"):
		if !res.IsSingular() && recordKey != "" {
			if rnp, ok := res.(RecordNavigationProvider); ok {
				if title := rnp.RecordTitleByKey(r.Context(), recordKey); title != "" {
					crumbs = append(crumbs, wire.Breadcrumb{Label: title, URL: resURL + "/" + recordKey})
				}
			}
		}
		return append(crumbs, wire.Breadcrumb{Label: "Edit"})
	case suffix != "":
		label := "View"
		if recordKey != "" {
			if rnp, ok := res.(RecordNavigationProvider); ok {
				if title := rnp.RecordTitleByKey(r.Context(), recordKey); title != "" {
					label = title
				}
			}
		}
		return append(crumbs, wire.Breadcrumb{Label: label})
	default:
		return crumbs
	}
}

func (p *Panel) redirectToCluster(r *web.Request, cluster Cluster) *web.Response {
	user, _ := CurrentUser(r.Context())
	slug := strings.Trim(cluster.Slug, "/")
	tenant, _ := CurrentTenant(r.Context())
	baseURL := p.activeBaseURL(tenant)

	type candidate struct {
		sort int
		url  string
	}
	var candidates []candidate
	for _, page := range p.pages {
		if cp, ok := page.(ClusteredPage); ok && strings.Trim(cp.Cluster(), "/") == slug && page.CanAccess(r.Context(), user) {
			item := page.Navigation(r.Context(), baseURL)
			candidates = append(candidates, candidate{sort: item.Sort, url: item.URL})
		}
	}
	for _, res := range p.resources {
		if strings.Trim(res.Cluster(), "/") == slug && res.CanAccess(r.Context(), user, "viewAny", "") {
			item := res.Navigation(r.Context(), baseURL)
			candidates = append(candidates, candidate{sort: item.Sort, url: item.URL})
		}
	}
	if len(candidates) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].sort < candidates[j].sort })
	return web.Redirect(candidates[0].url)
}

func (p *Panel) buildActiveCluster(r *web.Request, user PanelUser, baseURL string) *wire.ClusterNav {
	currentPath := strings.TrimSuffix(r.URL.Path, "/")
	for _, c := range p.clusters {
		slug := strings.Trim(c.Slug, "/")
		prefix := baseURL + "/" + slug
		if !strings.HasPrefix(currentPath, prefix) {
			continue
		}
		var items []wire.NavItem
		for _, page := range p.pages {
			if cp, ok := page.(ClusteredPage); ok && cp.Cluster() == slug && page.CanAccess(r.Context(), user) {
				item := page.Navigation(r.Context(), baseURL)
				item.Active = strings.TrimSuffix(item.URL, "/") == currentPath
				items = append(items, item)
			}
		}
		for _, res := range p.resources {
			if res.Cluster() == slug && res.CanAccess(r.Context(), user, "viewAny", "") {
				item := res.Navigation(r.Context(), baseURL)
				item.Active = strings.HasPrefix(currentPath, strings.TrimSuffix(item.URL, "/"))
				items = append(items, item)
			}
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Sort < items[j].Sort })
		return &wire.ClusterNav{
			Slug:  slug,
			Title: c.Title,
			Items: items,
		}
	}
	return nil
}

// -----------------------------------------------------------------------------
// Tenant Registration & Tenant Profile Handlers
// -----------------------------------------------------------------------------

func (p *Panel) handleTenantRegistrationPage(tr TenantRegistrar) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		bp := tr.RegisterTenantSchema()
		ec := schema.NewEvalContext(r.Context())
		ec.Operation = "create"
		ec.PanelID = p.id
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
		ec.Translate = p.translateFunc()
		ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
		if u, ok := CurrentUser(r.Context()); ok {
			ec.UserID = u.FilagoID()
		}
		tok := signPageContextToken(r, "_tenant_registration", "create")
		payload, err := schema.Evaluate(bp, ec, tok, 1)
		if err != nil {
			return web.Fail(err)
		}
		return inertia.Render("Filago/TenantForm", inertia.Props{
			"title":      "Register workspace",
			"mode":       "register",
			"submit_url": p.path + "/tenants/new",
			"method":     "post",
			"csrf_token": csrfToken(r),
			"schema":     payload,
		})
	}
}

func (p *Panel) handleTenantRegistrationStore(tr TenantRegistrar) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		user, _ := CurrentUser(r.Context())
		incoming, err := decodeStateBody(r)
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		bp := tr.RegisterTenantSchema()
		filtered := incoming
		var committed []schema.CommittedUpload
		if bp != nil {
			ec := schema.NewEvalContext(r.Context())
			ec.Operation = "create"
			ec.PanelID = p.id
			ec.UserID = user.FilagoID()
			ec.Locale = p.locale
			ec.UploadStager = p.uploadStager
			ec.Translate = p.translateFunc()
			ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
			ec.State = schema.CloneState(incoming)
			allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
			if len(errs) > 0 {
				return web.JSON(map[string]any{
					"wire_version": wire.Version,
					"errors":       errs,
				}).WithStatus(http.StatusUnprocessableEntity)
			}
			filtered = filterAllowedState(ec.State, allowed)
			var uploadErrs map[string][]string
			committed, uploadErrs = schema.CommitUploadsWithExisting(r.Context(), bp, p.uploadStager, user.FilagoID(), filtered, nil)
			if len(uploadErrs) > 0 {
				return web.JSON(map[string]any{
					"wire_version": wire.Version,
					"errors":       uploadErrs,
				}).WithStatus(http.StatusUnprocessableEntity)
			}
		}

		created, err := tr.CreateTenant(r.Context(), user, filtered)
		if err != nil {
			schema.CleanupCommittedUploads(r.Context(), p.uploadStager, committed)
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"error":        err.Error(),
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		if p.broadcaster != nil {
			p.broadcaster.SendFlash(r, notify.Success("Workspace created").Build())
		}
		dest := p.activeBaseURL(created)
		if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
			return web.Created(map[string]any{
				"wire_version": wire.Version,
				"slug":         created.TenantSlug(),
				"tenant": wire.TenantSummary{
					ID:   created.TenantID(),
					Slug: created.TenantSlug(),
					Name: created.TenantName(),
				},
				"redirect_url": dest,
			})
		}
		return web.Redirect(dest)
	}
}

func (p *Panel) handleTenantProfileShow(tpp TenantProfileProvider) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		tenant, ok := CurrentTenant(r.Context())
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		state, err := tpp.HydrateTenant(r.Context(), tenant)
		if err != nil {
			return web.Fail(err)
		}
		bp := tpp.TenantProfileSchema()
		ec := schema.NewEvalContext(r.Context())
		ec.Operation = "edit"
		ec.PanelID = p.id
		ec.TenantID = tenant.TenantID()
		ec.RecordKey = tenant.TenantID()
		ec.Record = tenant
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
		ec.State = schema.CloneState(state)
		if u, ok := CurrentUser(r.Context()); ok {
			ec.UserID = u.FilagoID()
		}
		tok := signPageContextToken(r, "_tenant_profile", "edit")
		payload, err := schema.Evaluate(bp, ec, tok, 1)
		if err != nil {
			return web.Fail(err)
		}
		submitURL := p.activeBaseURL(tenant) + "/tenant-profile"
		return inertia.Render("Filago/TenantForm", inertia.Props{
			"title":      tenant.TenantName() + " Settings",
			"mode":       "profile",
			"submit_url": submitURL,
			"method":     "put",
			"csrf_token": csrfToken(r),
			"tenant": wire.TenantSummary{
				ID:   tenant.TenantID(),
				Slug: tenant.TenantSlug(),
				Name: tenant.TenantName(),
			},
			"schema": payload,
		})
	}
}

func (p *Panel) handleTenantProfileUpdate(tpp TenantProfileProvider) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		tenant, ok := CurrentTenant(r.Context())
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		user, _ := CurrentUser(r.Context())
		incoming, err := decodeStateBody(r)
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		bp := tpp.TenantProfileSchema()
		filtered := incoming
		var committed []schema.CommittedUpload
		if bp != nil {
			existingState, err := tpp.HydrateTenant(r.Context(), tenant)
			if err != nil {
				return web.Fail(err)
			}
			ec := schema.NewEvalContext(r.Context())
			ec.Operation = "edit"
			ec.PanelID = p.id
			ec.TenantID = tenant.TenantID()
			ec.UserID = user.FilagoID()
			ec.RecordKey = tenant.TenantID()
			ec.Record = tenant
			ec.Locale = p.locale
			ec.UploadStager = p.uploadStager
			ec.Translate = p.translateFunc()
			ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
			ec.State = schema.CloneState(incoming)
			allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
			if len(errs) > 0 {
				return web.JSON(map[string]any{
					"wire_version": wire.Version,
					"errors":       errs,
				}).WithStatus(http.StatusUnprocessableEntity)
			}
			filtered = filterAllowedState(ec.State, allowed)
			var uploadErrs map[string][]string
			committed, uploadErrs = schema.CommitUploadsWithExisting(r.Context(), bp, p.uploadStager, user.FilagoID(), filtered, existingState)
			if len(uploadErrs) > 0 {
				return web.JSON(map[string]any{
					"wire_version": wire.Version,
					"errors":       uploadErrs,
				}).WithStatus(http.StatusUnprocessableEntity)
			}
		}

		if err := tpp.UpdateTenant(r.Context(), tenant, filtered); err != nil {
			schema.CleanupCommittedUploads(r.Context(), p.uploadStager, committed)
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"error":        err.Error(),
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		if p.broadcaster != nil {
			p.broadcaster.SendFlash(r, notify.Success("Workspace settings saved").Build())
		}
		if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"ok":           true,
			})
		}
		return web.Redirect(p.activeBaseURL(tenant) + "/tenant-profile")
	}
}

// -----------------------------------------------------------------------------
// Default Dashboard & Sub-Protocol Endpoint Implementations
// -----------------------------------------------------------------------------

func (p *Panel) handleDefaultDashboard(r *web.Request) *web.Response {
	filters := extractDashboardFilters(r)
	tid := CurrentTenantID(r.Context())
	if tid != "" {
		filters["tenant_id"] = tid
	}
	panelChannel := notify.PanelChannel(p.id, tid)
	props, err := widget.BuildInertiaPropsWithLive(r.Context(), p.widgets, filters, panelChannel)
	if err != nil {
		return web.Fail(err)
	}
	props["title"] = "Dashboard"
	return inertia.Render("Filago/Dashboard", props)
}

func (p *Panel) handleGlobalSearch(r *web.Request) *web.Response {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		return web.JSON([]wire.SearchResult{})
	}
	limit := 5
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 25 {
			limit = n
		}
	}

	user, _ := CurrentUser(r.Context())
	var searchable []RegisteredResource
	for _, res := range p.resources {
		if res.CanAccess(r.Context(), user, "viewAny", "") {
			searchable = append(searchable, res)
		}
	}
	if len(searchable) == 0 {
		return web.JSON([]wire.SearchResult{})
	}

	// Fan out concurrently across authorized resources via go.laravel.com/task.Map.
	concurrency := len(searchable)
	if concurrency > 8 {
		concurrency = 8
	}
	buckets, err := task.Map(r.Context(), searchable, concurrency, func(ctx context.Context, res RegisteredResource) ([]wire.SearchResult, error) {
		hits, err := res.GlobalSearch(ctx, q, limit)
		if err != nil {
			return nil, nil
		}
		return hits, nil
	})
	if err != nil {
		return web.Fail(err)
	}

	var combined []wire.SearchResult
	for _, b := range buckets {
		combined = append(combined, b...)
	}
	if combined == nil {
		combined = []wire.SearchResult{}
	}
	return web.JSON(combined)
}

func (p *Panel) verifyRequestToken(r *web.Request, token string) (security.ContextClaims, error) {
	user, _ := CurrentUser(r.Context())
	claims, err := p.signer.Verify(token, user.FilagoID(), CurrentSessionID(r.Context()), CurrentTenantID(r.Context()))
	if err != nil {
		return security.ContextClaims{}, err
	}
	if claims.PanelID != p.id {
		return security.ContextClaims{}, security.ErrScopeMismatch
	}
	return claims, nil
}

func parseRelationPageClaim(pageClaim string) (relKey, parentKey string, ok bool) {
	if !strings.HasPrefix(pageClaim, "relation:") {
		return "", "", false
	}
	rest := strings.TrimPrefix(pageClaim, "relation:")
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (p *Panel) relationshipOptionsLoader() schema.RelationshipOptionsFunc {
	return func(ec *schema.EvalContext, relation, titleAttr, search string, limit int) ([]wire.SelectOption, error) {
		ctx := context.Background()
		if ec != nil && ec.Ctx != nil {
			ctx = ec.Ctx
		}
		user, ok := CurrentUser(ctx)
		if !ok {
			return nil, nil
		}
		key := strings.ToLower(strings.Trim(relation, "/"))
		candidates := []string{key, key + "s"}
		if strings.HasSuffix(key, "y") && len(key) > 1 {
			candidates = append(candidates, key[:len(key)-1]+"ies")
		}
		if strings.HasSuffix(key, "s") && len(key) > 1 {
			candidates = append(candidates, key[:len(key)-1])
		}
		for _, slug := range candidates {
			if res, exists := p.resourceMap[slug]; exists {
				if src, ok := res.(RelationshipOptionSource); ok {
					return src.LoadRelationshipOptions(ctx, user, titleAttr, search, limit)
				}
			}
		}
		return nil, nil
	}
}

func (p *Panel) loadRelationContext(ctx context.Context, user PanelUser, resourceSlug, relKey, parentKey string) (context.Context, InteractiveRelationManager, int) {
	res, ok := p.resourceMap[resourceSlug]
	if !ok {
		return ctx, nil, http.StatusNotFound
	}
	if !res.CanAccess(ctx, user, "view", parentKey) {
		return ctx, nil, http.StatusForbidden
	}
	lookup, ok := res.(RelationManagerLookup)
	if !ok {
		return ctx, nil, http.StatusNotFound
	}
	rm, ok := lookup.RelationManagerByKey(relKey)
	if !ok || rm == nil {
		return ctx, nil, http.StatusNotFound
	}
	if loader, ok := res.(RecordLoader); ok {
		parentRec, err := loader.LoadRecord(ctx, parentKey)
		if err != nil {
			return ctx, nil, http.StatusNotFound
		}
		if !rm.CanViewForParent(ctx, parentRec) {
			return ctx, nil, http.StatusForbidden
		}
		ctx = withParentRecord(ctx, parentRec)
	}
	ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	ctx = withParentCanUpdate(ctx, res.CanAccess(ctx, user, "update", parentKey))
	irm, ok := rm.(InteractiveRelationManager)
	if !ok {
		return ctx, nil, http.StatusNotImplemented
	}
	return ctx, irm, http.StatusOK
}

func (p *Panel) resolveSubProtocolSchema(r *web.Request, claims security.ContextClaims) (*schema.Blueprint, map[string]any, any, context.Context, int) {
	ctx := r.Context()
	user, _ := CurrentUser(ctx)

	if claims.Page == "_tenant_registration" {
		tr, ok := p.tenant.(TenantRegistrar)
		if !ok {
			return nil, nil, nil, ctx, http.StatusNotFound
		}
		return tr.RegisterTenantSchema(), make(map[string]any), nil, ctx, http.StatusOK
	}
	if claims.Page == "_tenant_profile" {
		tpp, ok := p.tenant.(TenantProfileProvider)
		tenant, hasTenant := CurrentTenant(ctx)
		if !ok || !hasTenant {
			return nil, nil, nil, ctx, http.StatusNotFound
		}
		state, err := tpp.HydrateTenant(ctx, tenant)
		if err != nil {
			return nil, nil, nil, ctx, http.StatusInternalServerError
		}
		return tpp.TenantProfileSchema(), state, tenant, ctx, http.StatusOK
	}

	if claims.Resource != "" {
		// RelationManager modal schema evaluation (claims.Page == "relation:{relKey}:{parentKey}").
		if relKey, parentKey, isRel := parseRelationPageClaim(claims.Page); isRel {
			relCtx, irm, status := p.loadRelationContext(ctx, user, claims.Resource, relKey, parentKey)
			if status != http.StatusOK {
				return nil, nil, nil, ctx, status
			}
			bp, state, rec, err := irm.ResolveSchema(relCtx, parentKey, claims.Operation, claims.RecordKey)
			if err != nil {
				return nil, nil, nil, relCtx, http.StatusNotFound
			}
			// Re-verify action authorization when resolving a relation action schema.
			parts := strings.Split(claims.Operation, ".")
			frames := make([]wire.MountFrame, 0, len(parts))
			for _, part := range parts {
				frames = append(frames, wire.MountFrame{Action: part, RecordKey: claims.RecordKey})
			}
			if act, aerr := irm.ResolveAction(relCtx, parentKey, frames); aerr == nil && act != nil {
				ec := schema.NewEvalContext(relCtx)
				ec.Operation = claims.Operation
				ec.PanelID = p.id
				ec.TenantID = CurrentTenantID(relCtx)
				ec.UserID = claims.UserID
				ec.RecordKey = claims.RecordKey
				ec.Record = rec
				if (act.Visible != nil && !act.Visible(ec)) ||
					(act.Authorize != nil && !act.Authorize(ec)) ||
					(act.Disabled != nil && act.Disabled(ec)) {
					return nil, nil, nil, relCtx, http.StatusForbidden
				}
			}
			return bp, state, rec, relCtx, http.StatusOK
		}

		res, ok := p.resourceMap[claims.Resource]
		if !ok {
			return nil, nil, nil, ctx, http.StatusNotFound
		}

		// Strictly verify resource/action authorization for the claimed operation before
		// resolving schemas (prevents an index "table" token from enumerating create-form options).
		switch claims.Operation {
		case "table":
			return nil, nil, nil, ctx, http.StatusForbidden
		case "create":
			if !res.CanAccess(ctx, user, "create", "") {
				return nil, nil, nil, ctx, http.StatusForbidden
			}
		case "edit":
			if !res.CanAccess(ctx, user, "update", claims.RecordKey) {
				return nil, nil, nil, ctx, http.StatusForbidden
			}
		case "view":
			if !res.CanAccess(ctx, user, "view", claims.RecordKey) {
				return nil, nil, nil, ctx, http.StatusForbidden
			}
		default:
			parts := strings.Split(claims.Operation, ".")
			frames := make([]wire.MountFrame, 0, len(parts))
			for _, part := range parts {
				frames = append(frames, wire.MountFrame{Action: part, RecordKey: claims.RecordKey})
			}
			act, err := res.ResolveAction(ctx, frames)
			if err != nil || act == nil {
				return nil, nil, nil, ctx, http.StatusForbidden
			}
			var loadedRec any
			if claims.RecordKey != "" {
				if loader, ok := res.(RecordLoader); ok {
					if rec, lerr := loader.LoadRecord(ctx, claims.RecordKey); lerr == nil {
						loadedRec = rec
					}
				}
			}
			ec := schema.NewEvalContext(ctx)
			ec.Operation = claims.Operation
			ec.PanelID = p.id
			ec.TenantID = CurrentTenantID(ctx)
			ec.UserID = claims.UserID
			ec.RecordKey = claims.RecordKey
			ec.Record = loadedRec
			if (act.Visible != nil && !act.Visible(ec)) ||
				(act.Authorize != nil && !act.Authorize(ec)) ||
				(act.Disabled != nil && act.Disabled(ec)) {
				return nil, nil, nil, ctx, http.StatusForbidden
			}
		}

		if rsr, ok := res.(RecordSchemaResolver); ok {
			bp, state, rec, err := rsr.ResolveSchemaWithRecord(ctx, claims.Operation, claims.RecordKey)
			if err != nil {
				return nil, nil, nil, ctx, http.StatusNotFound
			}
			return bp, state, rec, ctx, http.StatusOK
		}
		bp, state, err := res.ResolveSchema(ctx, claims.Operation, claims.RecordKey)
		if err != nil {
			return nil, nil, nil, ctx, http.StatusNotFound
		}
		return bp, state, nil, ctx, http.StatusOK
	}

	if claims.Page != "" {
		pg, ok := p.pageMap[pageSlugFromClaim(claims.Page)]
		if !ok {
			return nil, nil, nil, ctx, http.StatusNotFound
		}
		if !pg.CanAccess(ctx, user) {
			return nil, nil, nil, ctx, http.StatusForbidden
		}
		if psr, ok := pg.(PageSchemaResolver); ok {
			bp, state, err := psr.ResolvePageSchema(ctx, claims.Operation)
			if err != nil {
				return nil, nil, nil, ctx, http.StatusNotFound
			}
			return bp, state, nil, ctx, http.StatusOK
		}
		if fp, ok := pg.(FormPage); ok && fp.FormSchema() != nil {
			return fp.FormSchema(), make(map[string]any), nil, ctx, http.StatusOK
		}
	}

	return nil, nil, nil, ctx, http.StatusNotFound
}

func (p *Panel) handleSchemaEvaluate(r *web.Request) *web.Response {
	var req wire.SchemaEvalRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	bp, prevState, rec, evalCtx, status := p.resolveSubProtocolSchema(r, claims)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	ec := schema.NewEvalContext(evalCtx)
	ec.Operation = claims.Operation
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(evalCtx)
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Record = rec
	ec.Locale = p.locale
	ec.UploadStager = p.uploadStager
	ec.Translate = p.translateFunc()
	ec.LoadRelationshipOptions = p.relationshipOptionsLoader()

	resp, err := schema.EvaluatePatch(bp, ec, req, prevState)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(resp)
}

func (p *Panel) handleSchemaOptions(r *web.Request) *web.Response {
	tok := r.URL.Query().Get("context_token")
	fieldPath := r.URL.Query().Get("path")
	search := r.URL.Query().Get("search")

	claims, err := p.verifyRequestToken(r, tok)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	bp, state, rec, evalCtx, status := p.resolveSubProtocolSchema(r, claims)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	ec := schema.NewEvalContext(evalCtx)
	ec.Operation = claims.Operation
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(evalCtx)
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Record = rec
	ec.Locale = p.locale
	ec.UploadStager = p.uploadStager
	ec.Translate = p.translateFunc()
	ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
	ec.State = state

	opts, err := schema.SearchOptions(bp, ec, fieldPath, search)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if opts == nil {
		opts = []wire.SelectOption{}
	}
	return web.JSON(wire.SchemaOptionsResponse{
		WireVersion: wire.Version,
		Options:     opts,
	})
}

func (p *Panel) handleSchemaValidateStep(r *web.Request) *web.Response {
	var req wire.WizardValidateRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	bp, _, rec, evalCtx, status := p.resolveSubProtocolSchema(r, claims)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	ec := schema.NewEvalContext(evalCtx)
	ec.Operation = claims.Operation
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(evalCtx)
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Record = rec
	ec.Locale = p.locale
	ec.UploadStager = p.uploadStager
	ec.Translate = p.translateFunc()
	ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
	ec.State = schema.CloneState(req.State)

	errs := schema.ValidateWizardStepByID(bp, req.WizardID, req.StepIndex, ec)
	if len(errs) > 0 {
		return web.JSON(wire.WizardValidateResponse{
			WireVersion: wire.Version,
			Valid:       false,
			Errors:      errs,
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.JSON(wire.WizardValidateResponse{
		WireVersion: wire.Version,
		Valid:       true,
	})
}

func (p *Panel) handleRelationTable(r *web.Request) *web.Response {
	q := r.URL.Query()
	tok := strings.TrimSpace(q.Get("context_token"))
	if tok == "" {
		return web.Abort(http.StatusForbidden)
	}
	claims, err := p.verifyRequestToken(r, tok)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	resourceSlug := strings.Trim(claims.Resource, "/")
	var recordKey, relationKey string
	if strings.HasPrefix(claims.Operation, "relation:") {
		relationKey = strings.TrimPrefix(claims.Operation, "relation:")
		recordKey = claims.RecordKey
	} else if rk, pk, ok := parseRelationPageClaim(claims.Page); ok {
		relationKey = rk
		recordKey = pk
	}

	if resourceSlug == "" || recordKey == "" || relationKey == "" {
		return web.Abort(http.StatusForbidden)
	}

	user, _ := CurrentUser(r.Context())
	relCtx, irm, status := p.loadRelationContext(r.Context(), user, resourceSlug, relationKey, recordKey)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	ctxTok, err := p.signer.Sign(security.ContextClaims{
		PanelID:   p.id,
		TenantID:  CurrentTenantID(relCtx),
		UserID:    user.FilagoID(),
		SessionID: CurrentSessionID(relCtx),
		Resource:  resourceSlug,
		RecordKey: recordKey,
		Operation: "relation:" + relationKey,
	})
	if err != nil {
		return web.Fail(err)
	}

	params := parseTableQueryParams(r, table.RequestParams{
		TenantID:     CurrentTenantID(relCtx),
		ContextToken: ctxTok,
	})
	payload, err := irm.ExecuteTable(relCtx, recordKey, params)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(payload)
}

func (p *Panel) handleTableCellMutation(r *web.Request) *web.Response {
	var req wire.TableCellMutationRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	user, _ := CurrentUser(r.Context())

	if strings.HasPrefix(claims.Operation, "relation:") {
		relKey := strings.TrimPrefix(claims.Operation, "relation:")
		parentKey := claims.RecordKey
		relCtx, irm, status := p.loadRelationContext(r.Context(), user, claims.Resource, relKey, parentKey)
		if status != http.StatusOK {
			return web.Abort(status)
		}
		result := irm.MutateTableCell(relCtx, user, CurrentTenantID(relCtx), parentKey, req)
		if result.Response != nil {
			return web.JSON(result.Response).WithStatus(result.Status)
		}
		return web.JSON(result.ErrBody).WithStatus(result.Status)
	}

	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if claims.Operation != "table" {
		return web.Abort(http.StatusForbidden)
	}
	if claims.RecordKey != "" && claims.RecordKey != req.RecordKey {
		return web.Abort(http.StatusForbidden)
	}

	result := res.MutateTableCell(r.Context(), user, CurrentTenantID(r.Context()), req)
	if result.Response != nil {
		return web.JSON(result.Response).WithStatus(result.Status)
	}
	return web.JSON(result.ErrBody).WithStatus(result.Status)
}

func (p *Panel) handleTableReorder(r *web.Request) *web.Response {
	var req wire.TableReorderRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	user, _ := CurrentUser(r.Context())

	if strings.HasPrefix(claims.Operation, "relation:") {
		relKey := strings.TrimPrefix(claims.Operation, "relation:")
		parentKey := claims.RecordKey
		relCtx, irm, status := p.loadRelationContext(r.Context(), user, claims.Resource, relKey, parentKey)
		if status != http.StatusOK {
			return web.Abort(status)
		}
		if err := irm.ReorderTable(relCtx, user, CurrentTenantID(relCtx), parentKey, req.OrderedKeys); err != nil {
			return web.JSON(map[string]any{"wire_version": wire.Version, "error": err.Error()}).WithStatus(http.StatusForbidden)
		}
		return web.NoContent()
	}

	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if claims.Operation != "table" {
		return web.Abort(http.StatusForbidden)
	}
	if err := res.ReorderTable(r.Context(), user, CurrentTenantID(r.Context()), req.OrderedKeys); err != nil {
		return web.JSON(map[string]any{"wire_version": wire.Version, "error": err.Error()}).WithStatus(http.StatusForbidden)
	}
	return web.NoContent()
}

type resolvedActionTarget struct {
	act              *action.Action
	ctx              context.Context
	mountBaseClaims  security.ContextClaims
	record           any
	existingState    map[string]any
	resolveBulkKeys  func(ctx context.Context, query *wire.TableQueryState) ([]string, error)
	validateBulkKeys func(ctx context.Context, keys []string) ([]string, error)
}

func (p *Panel) resolveActionTarget(r *web.Request, claims security.ContextClaims, stack []wire.MountFrame, isSubmit bool) (resolvedActionTarget, int) {
	ctx := r.Context()
	user, _ := CurrentUser(ctx)
	tid := CurrentTenantID(ctx)

	// 1. RelationManager actions:
	//    - Mount arrives with claims.Operation == "relation:{relKey}" and claims.RecordKey == parentKey.
	//    - Submit arrives with claims.Page == "relation:{relKey}:{parentKey}" and claims.RecordKey == childKey.
	if claims.Resource != "" {
		var relKey, parentKey string
		isRelation := false
		if !isSubmit && strings.HasPrefix(claims.Operation, "relation:") {
			relKey = strings.TrimPrefix(claims.Operation, "relation:")
			parentKey = claims.RecordKey
			isRelation = true
		} else if rk, pk, ok := parseRelationPageClaim(claims.Page); ok {
			relKey, parentKey = rk, pk
			isRelation = true
		}
		if isRelation {
			if isSubmit && claims.RecordKey != "" {
				if stackKey := action.LastRecordKey(stack); stackKey != claims.RecordKey {
					return resolvedActionTarget{}, http.StatusForbidden
				}
			}
			relCtx, irm, status := p.loadRelationContext(ctx, user, claims.Resource, relKey, parentKey)
			if status != http.StatusOK {
				return resolvedActionTarget{}, status
			}
			act, err := irm.ResolveAction(relCtx, parentKey, stack)
			if err != nil {
				return resolvedActionTarget{}, http.StatusNotFound
			}
			baseClaims := claims
			baseClaims.Page = "relation:" + relKey + ":" + parentKey
			var childRec any
			var existingState map[string]any
			if childKey := action.LastRecordKey(stack); childKey != "" {
				if cl, ok := irm.(interface {
					LoadChild(context.Context, string, string) (any, error)
				}); ok {
					if rec, err := cl.LoadChild(relCtx, parentKey, childKey); err == nil {
						childRec = rec
						if hyd, ok := irm.(RecordStateHydrator); ok {
							if st, herr := hyd.HydrateRecordState(relCtx, rec); herr == nil {
								existingState = st
							}
						}
					}
				}
			}
			var validateBulk func(context.Context, []string) ([]string, error)
			if bv, ok := irm.(interface {
				FilterAuthorizedBulkKeys(ctx context.Context, user PanelUser, tenantID, parentKey string, keys []string) ([]string, error)
			}); ok {
				validateBulk = func(bctx context.Context, keys []string) ([]string, error) {
					return bv.FilterAuthorizedBulkKeys(bctx, user, tid, parentKey, keys)
				}
			}
			return resolvedActionTarget{
				act:             act,
				ctx:             relCtx,
				mountBaseClaims: baseClaims,
				record:          childRec,
				existingState:   existingState,
				resolveBulkKeys: func(bctx context.Context, query *wire.TableQueryState) ([]string, error) {
					return irm.ResolveBulkKeys(bctx, tid, parentKey, query)
				},
				validateBulkKeys: validateBulk,
			}, http.StatusOK
		}
	}

	// 2. Page / Dashboard actions (claims.Resource == "" && claims.Page != "").
	if claims.Resource == "" && claims.Page != "" {
		pg, ok := p.pageMap[pageSlugFromClaim(claims.Page)]
		if !ok {
			return resolvedActionTarget{}, http.StatusNotFound
		}
		if !pg.CanAccess(ctx, user) {
			return resolvedActionTarget{}, http.StatusForbidden
		}
		ap, ok := pg.(ActionablePage)
		if !ok {
			return resolvedActionTarget{}, http.StatusNotFound
		}
		act, err := action.NewRegistry(ap.Actions()...).Resolve(stack)
		if err != nil {
			return resolvedActionTarget{}, http.StatusNotFound
		}
		return resolvedActionTarget{
			act:             act,
			ctx:             ctx,
			mountBaseClaims: claims,
		}, http.StatusOK
	}

	// 3. Resource actions (including FormSubActions on Create/Edit pages).
	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return resolvedActionTarget{}, http.StatusNotFound
	}
	stackKey := action.LastRecordKey(stack)
	if claims.RecordKey != "" {
		if stackKey != "" && stackKey != claims.RecordKey {
			return resolvedActionTarget{}, http.StatusForbidden
		}
		if stackKey == "" && !(len(stack) > 0 && stack[len(stack)-1].ComponentPath != "") {
			return resolvedActionTarget{}, http.StatusForbidden
		}
	}

	act, err := res.ResolveAction(ctx, stack)
	if err != nil {
		return resolvedActionTarget{}, http.StatusNotFound
	}

	targetRecordKey := stackKey
	if targetRecordKey == "" {
		targetRecordKey = claims.RecordKey
	}
	var loadedRec any
	var existingState map[string]any
	if targetRecordKey != "" {
		if loader, ok := res.(RecordLoader); ok {
			if rec, err := loader.LoadRecord(ctx, targetRecordKey); err == nil {
				loadedRec = rec
				if hyd, ok := res.(RecordStateHydrator); ok {
					if st, herr := hyd.HydrateRecordState(ctx, rec); herr == nil {
						existingState = st
					}
				}
			}
		}
	}

	var bulkResolver func(context.Context, *wire.TableQueryState) ([]string, error)
	if bkr, ok := res.(BulkKeyResolver); ok {
		bulkResolver = func(bctx context.Context, query *wire.TableQueryState) ([]string, error) {
			return bkr.ResolveBulkKeys(bctx, tid, query)
		}
	}

	var bulkValidator func(context.Context, []string) ([]string, error)
	if bkv, ok := res.(BulkKeyValidator); ok {
		bulkValidator = func(bctx context.Context, keys []string) ([]string, error) {
			return bkv.FilterAuthorizedBulkKeys(bctx, user, tid, keys)
		}
	}

	return resolvedActionTarget{
		act:              act,
		ctx:              ctx,
		mountBaseClaims:  claims,
		record:           loadedRec,
		existingState:    existingState,
		resolveBulkKeys:  bulkResolver,
		validateBulkKeys: bulkValidator,
	}, http.StatusOK
}

func (p *Panel) handleActionMount(r *web.Request) *web.Response {
	var req wire.ActionMountRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	target, status := p.resolveActionTarget(r, claims, req.MountStack, false)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	ec := schema.NewEvalContext(target.ctx)
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(target.ctx)
	ec.UserID = claims.UserID
	ec.Record = target.record
	ec.Locale = p.locale
	ec.UploadStager = p.uploadStager
	ec.Translate = p.translateFunc()
	ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
	if claims.RecordKey != "" && !strings.HasPrefix(claims.Operation, "relation:") {
		ec.RecordKey = claims.RecordKey
	}

	mountRes := action.Mount(target.act, ec, p.signer, target.mountBaseClaims, req.MountStack)
	if mountRes.Err != nil {
		return web.Abort(mountRes.Status)
	}
	return web.JSON(mountRes.Response).WithStatus(mountRes.Status)
}

func (p *Panel) handleActionSubmit(r *web.Request) *web.Response {
	var req wire.ActionSubmitRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ActionToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	if claims.Operation != action.OperationName(req.MountStack) {
		return web.Abort(http.StatusForbidden)
	}

	target, status := p.resolveActionTarget(r, claims, req.MountStack, true)
	if status != http.StatusOK {
		return web.Abort(status)
	}

	if target.act.RequiresPasswordConfirm {
		if p.authProvider == nil {
			return web.Abort(http.StatusForbidden)
		}
		pv, ok := p.authProvider.(PasswordVerifier)
		if !ok {
			return web.Abort(http.StatusForbidden)
		}
		user, _ := CurrentUser(target.ctx)
		pw, _ := req.State["current_password"].(string)
		if strings.TrimSpace(pw) == "" {
			return web.JSON(wire.ActionSubmitResponse{
				WireVersion: wire.Version,
				Outcome:     wire.ActionOutcome{Type: "halt"},
				Errors: map[string][]string{
					"current_password": {"Current password is required."},
				},
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		if !pv.CheckPassword(r, user, pw) {
			return web.JSON(wire.ActionSubmitResponse{
				WireVersion: wire.Version,
				Outcome:     wire.ActionOutcome{Type: "halt"},
				Errors: map[string][]string{
					"current_password": {"The provided password does not match our records."},
				},
			}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	ec := schema.NewEvalContext(target.ctx)
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(target.ctx)
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Record = target.record
	ec.Locale = p.locale
	ec.UploadStager = p.uploadStager
	ec.Translate = p.translateFunc()
	ec.LoadRelationshipOptions = p.relationshipOptionsLoader()

	// Commit staged uploads ONLY AFTER Visible, Authorize, Disabled, and schema validation succeed.
	var committed []schema.CommittedUpload
	submitOpts := action.SubmitOptions{
		CommitUploads: func(ctx context.Context, bp *schema.Blueprint, state map[string]any) map[string][]string {
			var errs map[string][]string
			committed, errs = schema.CommitUploadsWithExisting(ctx, bp, p.uploadStager, claims.UserID, state, target.existingState)
			return errs
		},
		ResolveBulkKeys:  target.resolveBulkKeys,
		ValidateBulkKeys: target.validateBulkKeys,
	}

	submitRes := action.SubmitWithOptions(target.act, ec, req, submitOpts)
	if submitRes.Status >= http.StatusBadRequest && len(committed) > 0 {
		schema.CleanupCommittedUploads(r.Context(), p.uploadStager, committed)
	}
	if submitRes.Response != nil {
		return web.JSON(submitRes.Response).WithStatus(submitRes.Status)
	}
	if submitRes.Err != nil {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"error":        submitRes.Err.Error(),
		}).WithStatus(submitRes.Status)
	}
	return web.Abort(submitRes.Status)
}

type uploadStageInput struct {
	File *web.Upload `json:"file"`
}

func (p *Panel) handleUploadStage(r *web.Request) *web.Response {
	if p.uploadStager == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	input, err := r.Bind[uploadStageInput]()
	if err != nil || input.File == nil {
		return web.Abort(http.StatusBadRequest)
	}

	f, err := input.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer f.Close()

	user, _ := CurrentUser(r.Context())
	tok, meta, err := p.uploadStager.Stage(r.Context(), user.FilagoID(), input.File.Name, input.File.ContentType(), f)
	if err != nil {
		if errors.Is(err, schema.ErrUploadTooLarge) || errors.Is(err, schema.ErrUploadDisallowedMIME) {
			return web.JSON(map[string]any{"wire_version": wire.Version, "error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
		}
		return web.Fail(err)
	}

	return web.Created(wire.UploadStageResponse{
		WireVersion: wire.Version,
		Token:       tok,
		Meta:        meta,
	})
}

func isActiveScriptableMIME(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	switch m {
	case "text/html", "application/xhtml+xml", "image/svg+xml", "text/xml", "application/xml", "text/javascript", "application/javascript":
		return true
	default:
		return strings.Contains(m, "html") || strings.Contains(m, "svg") || strings.Contains(m, "javascript")
	}
}

func (p *Panel) handleUploadPreview(r *web.Request) *web.Response {
	previewer, ok := p.uploadStager.(schema.UploadPreviewer)
	if !ok {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	token := r.PathValue("token")
	rc, meta, err := previewer.Preview(r.Context(), user.FilagoID(), token)
	if err != nil {
		if errors.Is(err, schema.ErrUploadOwnerMismatch) || errors.Is(err, schema.ErrUploadTokenInvalid) || errors.Is(err, schema.ErrUploadExpired) {
			return web.Abort(http.StatusForbidden)
		}
		return web.Abort(http.StatusNotFound)
	}
	defer rc.Close()

	body, err := io.ReadAll(rc)
	if err != nil {
		return web.Fail(err)
	}
	headers := http.Header{
		"Content-Type":            {meta.MIME},
		"X-Content-Type-Options":  {"nosniff"},
		"Content-Security-Policy": {"sandbox"},
	}
	if isActiveScriptableMIME(meta.MIME) {
		safeName := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(meta.Name)
		if safeName == "" {
			safeName = "download"
		}
		headers.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	}
	res := &web.Response{
		Status: http.StatusOK,
		Header: headers,
		Body:   body,
	}
	return res
}

func (p *Panel) handleUploadDelete(r *web.Request) *web.Response {
	if p.uploadStager == nil {
		return web.Abort(http.StatusNotImplemented)
	}
	user, _ := CurrentUser(r.Context())
	token := r.PathValue("token")
	if token == "" {
		return web.Abort(http.StatusBadRequest)
	}
	if err := p.uploadStager.DeleteTemp(r.Context(), user.FilagoID(), token); err != nil {
		if errors.Is(err, schema.ErrUploadOwnerMismatch) || errors.Is(err, schema.ErrUploadTokenInvalid) || errors.Is(err, schema.ErrUploadExpired) {
			return web.Abort(http.StatusForbidden)
		}
		return web.Abort(http.StatusNotFound)
	}
	return web.NoContent()
}

func readFromStorageSafely(ctx context.Context, diskName, filePath string) (contents []byte, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("storage disk unavailable")
		}
	}()
	if diskName != "" {
		return storage.Use(diskName).Get(ctx, filePath)
	}
	return storage.Get(ctx, filePath)
}

func (p *Panel) handleExportDownload(r *web.Request) *web.Response {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		return web.Abort(http.StatusBadRequest)
	}
	user, _ := CurrentUser(r.Context())
	rec, err := action.FindExport(r.Context(), id, user.FilagoID(), CurrentTenantID(r.Context()))
	if err != nil {
		if errors.Is(err, action.ErrTransferNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	if rec.FileName == "" {
		return web.Abort(http.StatusNotFound)
	}

	contents, err := readFromStorageSafely(r.Context(), rec.FileDisk, rec.FileName)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	baseName := path.Base(strings.ReplaceAll(rec.FileName, "\\", "/"))
	contentType := "text/csv; charset=utf-8"
	if strings.HasSuffix(strings.ToLower(baseName), ".xlsx") {
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {contentType},
			"Content-Disposition":    {fmt.Sprintf("attachment; filename=%q", baseName)},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: contents,
	}
}

func (p *Panel) handleImportFailed(r *web.Request) *web.Response {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	if id == "" {
		return web.Abort(http.StatusBadRequest)
	}
	user, _ := CurrentUser(r.Context())
	rec, err := action.FindImport(r.Context(), id, user.FilagoID(), CurrentTenantID(r.Context()))
	if err != nil {
		if errors.Is(err, action.ErrTransferNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	candidates := []string{
		fmt.Sprintf("filago-imports/%s-failed.csv", rec.ID),
		fmt.Sprintf("failed_rows/%s.csv", rec.ID),
	}
	if rec.FilePath != "" {
		candidates = append(candidates, strings.TrimSuffix(rec.FilePath, ".csv")+"-failed.csv")
		if strings.Contains(rec.FilePath, "failed") {
			candidates = append(candidates, rec.FilePath)
		}
	}

	var contents []byte
	found := false
	for _, pth := range candidates {
		if b, err := readFromStorageSafely(r.Context(), "", pth); err == nil {
			contents = b
			found = true
			break
		}
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"text/csv; charset=utf-8"},
			"Content-Disposition":    {fmt.Sprintf("attachment; filename=%q", fmt.Sprintf("import-%s-failed-rows.csv", rec.ID))},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: contents,
	}
}

func (p *Panel) handleNotificationsIndex(r *web.Request) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.JSON([]wire.Notification{})
	}
	user, _ := CurrentUser(r.Context())
	items, err := notify.ListDatabase(r.Context(), user.FilagoID(), CurrentTenantID(r.Context()), 25)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(items)
}

func (p *Panel) handleNotificationsRead(r *web.Request) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.NoContent()
	}
	user, _ := CurrentUser(r.Context())
	var payload struct {
		ID string `json:"id"`
	}
	_ = r.JSONInto(&payload)

	var err error
	if payload.ID != "" {
		err = notify.MarkRead(r.Context(), user.FilagoID(), payload.ID)
	} else {
		err = notify.MarkAllRead(r.Context(), user.FilagoID(), CurrentTenantID(r.Context()))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func (p *Panel) handleNotificationDelete(r *web.Request) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.NoContent()
	}
	user, _ := CurrentUser(r.Context())
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		return web.Abort(http.StatusBadRequest)
	}
	if err := notify.DeleteDatabase(r.Context(), user.FilagoID(), id); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func (p *Panel) handleNotificationsClear(r *web.Request) *web.Response {
	if !hasDatabase(r.Context()) {
		return web.NoContent()
	}
	user, _ := CurrentUser(r.Context())
	if err := notify.ClearDatabase(r.Context(), user.FilagoID(), CurrentTenantID(r.Context())); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
