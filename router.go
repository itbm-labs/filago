package filago

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// RegisterRoutes boots and freezes the Panel, then mounts all Panel, Auth, Sub-Protocol,
// Cluster, Page, and Resource routes onto a Laravel Go *routing.Router.
func (p *Panel) RegisterRoutes(route *routing.Router) error {
	if err := p.Boot(); err != nil {
		return err
	}

	target := route
	if p.domain != "" {
		target = target.Domain(p.domain)
	}

	// 0. Public panel auth & MFA pages (outside authenticated panel middleware).
	if p.loginOn {
		target.Get(p.path+"/login", p.handleAuthPage("login"))
	}
	if p.registrationOn {
		target.Get(p.path+"/register", p.handleAuthPage("register"))
	}
	if p.passwordResetOn {
		target.Get(p.path+"/password-reset", p.handleAuthPage("password_reset"))
	}
	if p.mfaOn {
		target.Get(p.path+"/mfa", p.handleAuthPage("mfa"))
	}

	base := p.basePrefix()

	// 1. Sub-protocol endpoints (all enforce Auth + Tenant + HMAC ContextSigner).
	if p.searchOn {
		target.Get(base+"/_search", p.wrap(p.handleGlobalSearch))
	}
	target.Post(base+"/_schema/evaluate", p.wrap(p.handleSchemaEvaluate))
	target.Get(base+"/_schema/options", p.wrap(p.handleSchemaOptions))
	target.Patch(base+"/_table/cell", p.wrap(p.handleTableCellMutation))
	target.Post(base+"/_table/reorder", p.wrap(p.handleTableReorder))
	target.Post(base+"/_action/mount", p.wrap(p.handleActionMount))
	target.Post(base+"/_action/submit", p.wrap(p.handleActionSubmit))
	target.Post(base+"/_uploads/stage", p.wrap(p.handleUploadStage))
	target.Get(base+"/_uploads/preview/{token}", p.wrap(p.handleUploadPreview))
	target.Get(base+"/_notifications", p.wrap(p.handleNotificationsIndex))
	target.Post(base+"/_notifications/read", p.wrap(p.handleNotificationsRead))

	// 2. Panel root dashboard
	if rootPage, ok := p.pageMap[""]; ok {
		target.Get(base, p.wrap(rootPage.Handle))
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

func (p *Panel) basePrefix() string {
	if p.tenant != nil {
		return fmt.Sprintf("%s/{%s}", p.path, p.tenant.SlugParam())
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
	base := p.path
	if t, ok := CurrentTenant(ctx); ok {
		base += "/" + t.TenantSlug()
	}
	if r.Cluster() != "" {
		base += "/" + r.Cluster()
	}
	if parent := strings.Trim(r.ParentSlug(), "/"); parent != "" {
		base += "/" + parent + "/" + CurrentParentKey(ctx)
	}
	return base + "/" + strings.Trim(r.Slug(), "/")
}

func (p *Panel) resolveUser(r *web.Request) (PanelUser, bool) {
	if p.userResolver == nil {
		return nil, false
	}
	return p.userResolver(r)
}

func (p *Panel) sessionIDForRequest(r *web.Request) string {
	if r.HasSession() {
		if id := r.Session().ID(); id != "" {
			return id
		}
	}
	if tok := r.Header.Get("X-Filago-Session"); tok != "" {
		return tok
	}
	return ""
}

func (p *Panel) wrap(handler func(*web.Request) *web.Response) web.Handler {
	core := func(r *web.Request) *web.Response {
		user, ok := p.resolveUser(r)
		if !ok {
			return web.Abort(http.StatusUnauthorized)
		}
		if !user.CanAccessPanel(r.Context(), p.id) {
			return web.Abort(http.StatusForbidden)
		}

		var activeTenant Tenant
		if p.tenant != nil {
			t, err := p.tenant.ResolveTenant(r)
			if err != nil || t == nil || !p.tenant.CanAccessTenant(r.Context(), user, t.TenantID()) {
				return web.Abort(http.StatusForbidden)
			}
			activeTenant = t
		}

		sessionID := p.sessionIDForRequest(r)
		r = withRequestContext(r, p, user, activeTenant, sessionID)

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
	baseURL := p.path
	tenantID := ""
	var tenantSummary *wire.TenantSummary
	var userTenants []wire.TenantSummary

	if tenant != nil {
		tenantID = tenant.TenantID()
		baseURL = p.path + "/" + tenant.TenantSlug()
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

	return wire.SharedProps{
		WireVersion: wire.Version,
		Panel: wire.PanelConfig{
			ID:                   p.id,
			Path:                 p.path,
			BrandName:            p.brandName,
			BrandLogo:            p.brandLogo,
			Favicon:              p.favicon,
			ViteTheme:            p.viteTheme,
			Locale:               p.locale,
			Dir:                  p.dir,
			DarkMode:             p.darkMode,
			Colors:               p.colors,
			Layout:               p.layout,
			UnsavedChangesAlerts: p.unsavedChangesAlerts,
			GlobalSearchURL:      searchURL,
			UploadStageURL:       baseURL + "/_uploads/stage",
			Reverb:               reverbCfg,
		},
		Auth: wire.AuthProps{
			User: &wire.UserSummary{
				ID:        user.FilagoID(),
				Name:      user.FilagoName(),
				AvatarURL: user.FilagoAvatarURL(),
			},
			Tenant:  tenantSummary,
			Tenants: userTenants,
		},
		Navigation:         p.buildNavigation(r, user, baseURL),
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

	for _, page := range p.pages {
		if !page.CanAccess(r.Context(), user) {
			continue
		}
		if cp, ok := page.(ClusteredPage); ok && seenClusters[cp.Cluster()] {
			continue
		}
		item := page.Navigation(r.Context(), baseURL)
		item.Active = strings.TrimSuffix(item.URL, "/") == currentPath
		grouped[item.Group] = append(grouped[item.Group], item)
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

	var groups []wire.NavGroup
	for name, items := range grouped {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Sort < items[j].Sort })
		groups = append(groups, wire.NavGroup{
			Group:       name,
			Collapsible: name != "",
			Items:       items,
		})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Group < groups[j].Group })
	return groups
}

func (p *Panel) buildBreadcrumbs(r *web.Request, baseURL string) []wire.Breadcrumb {
	currentPath := strings.TrimSuffix(r.URL.Path, "/")
	crumbs := []wire.Breadcrumb{{Label: p.brandName, URL: baseURL}}
	var bestURL, bestLabel string
	for _, page := range p.pages {
		item := page.Navigation(r.Context(), baseURL)
		url := strings.TrimSuffix(item.URL, "/")
		if url != "" && strings.HasPrefix(currentPath, url) && len(url) > len(bestURL) {
			bestURL, bestLabel = url, item.Label
		}
	}
	for _, res := range p.resources {
		item := res.Navigation(r.Context(), baseURL)
		url := strings.TrimSuffix(item.URL, "/")
		if url != "" && strings.HasPrefix(currentPath, url) && len(url) > len(bestURL) {
			bestURL, bestLabel = url, item.Label
		}
	}
	if bestURL != "" && bestURL != currentPath {
		crumbs = append(crumbs, wire.Breadcrumb{Label: bestLabel, URL: bestURL})
		suffix := strings.TrimPrefix(currentPath, bestURL)
		switch {
		case strings.HasSuffix(suffix, "/edit"):
			crumbs = append(crumbs, wire.Breadcrumb{Label: "Edit"})
		case strings.HasSuffix(suffix, "/create"):
			crumbs = append(crumbs, wire.Breadcrumb{Label: "Create"})
		case suffix != "":
			crumbs = append(crumbs, wire.Breadcrumb{Label: "View"})
		}
	} else if bestURL == currentPath {
		crumbs = append(crumbs, wire.Breadcrumb{Label: bestLabel})
	}
	if len(crumbs) < 2 {
		return nil
	}
	return crumbs
}

func (p *Panel) redirectToCluster(r *web.Request, cluster Cluster) *web.Response {
	user, _ := CurrentUser(r.Context())
	slug := strings.Trim(cluster.Slug, "/")
	baseURL := p.path
	if t, ok := CurrentTenant(r.Context()); ok {
		baseURL += "/" + t.TenantSlug()
	}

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
// Default Dashboard, Auth Pages & Sub-Protocol Endpoint Implementations
// -----------------------------------------------------------------------------

func (p *Panel) handleAuthPage(mode string) web.Handler {
	return func(_ *web.Request) *web.Response {
		return inertia.Render("Filago/Auth", inertia.Props{
			"mode":         mode,
			"panel_id":     p.id,
			"brand_name":   p.brandName,
			"brand_logo":   p.brandLogo,
			"mfa_enabled":  p.mfaOn,
			"registration": p.registrationOn,
		})
	}
}

func (p *Panel) handleDefaultDashboard(r *web.Request) *web.Response {
	filters := extractDashboardFilters(r)
	if tid := CurrentTenantID(r.Context()); tid != "" {
		filters["tenant_id"] = tid
	}
	props, err := widget.BuildInertiaProps(r.Context(), p.widgets, filters)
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

func (p *Panel) handleSchemaEvaluate(r *web.Request) *web.Response {
	var req wire.SchemaEvalRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	claims, err := p.verifyRequestToken(r, req.ContextToken)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}

	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	bp, prevState, err := res.ResolveSchema(r.Context(), claims.Operation, claims.RecordKey)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	ec := schema.NewEvalContext(r.Context())
	ec.Operation = claims.Operation
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(r.Context())
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Locale = p.locale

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
	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	bp, state, err := res.ResolveSchema(r.Context(), claims.Operation, claims.RecordKey)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	ec := schema.NewEvalContext(r.Context())
	ec.Operation = claims.Operation
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(r.Context())
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.State = state

	opts, err := schema.SearchOptions(bp, ec, fieldPath, search)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(wire.SchemaOptionsResponse{
		WireVersion: wire.Version,
		Options:     opts,
	})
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

	user, _ := CurrentUser(r.Context())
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
	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if claims.Operation != "table" {
		return web.Abort(http.StatusForbidden)
	}
	user, _ := CurrentUser(r.Context())
	if err := res.ReorderTable(r.Context(), user, CurrentTenantID(r.Context()), req.OrderedKeys); err != nil {
		return web.JSON(map[string]any{"wire_version": wire.Version, "error": err.Error()}).WithStatus(http.StatusForbidden)
	}
	return web.NoContent()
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
	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if claims.RecordKey != "" {
		if stackKey := action.LastRecordKey(req.MountStack); stackKey != claims.RecordKey {
			return web.Abort(http.StatusForbidden)
		}
	}

	act, err := res.ResolveAction(r.Context(), req.MountStack)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	ec := schema.NewEvalContext(r.Context())
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(r.Context())
	ec.UserID = claims.UserID
	ec.Locale = p.locale

	mountRes := action.Mount(act, ec, p.signer, claims, req.MountStack)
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

	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if claims.RecordKey != "" {
		if stackKey := action.LastRecordKey(req.MountStack); stackKey != claims.RecordKey {
			return web.Abort(http.StatusForbidden)
		}
	}
	act, err := res.ResolveAction(r.Context(), req.MountStack)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	ec := schema.NewEvalContext(r.Context())
	ec.PanelID = p.id
	ec.TenantID = CurrentTenantID(r.Context())
	ec.UserID = claims.UserID
	ec.RecordKey = claims.RecordKey
	ec.Locale = p.locale

	if act.Schema != nil {
		if uploadErrs := schema.CommitUploads(r.Context(), act.Schema, p.uploadStager, claims.UserID, req.State); len(uploadErrs) > 0 {
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"error":        "One or more uploaded files could not be committed.",
				"errors":       uploadErrs,
			}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	submitRes := action.Submit(act, ec, req)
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
	res := &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {meta.MIME},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: body,
	}
	return res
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
