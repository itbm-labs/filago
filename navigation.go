package filago

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/wire"
)

// requestPath returns the path of r as it is in a URL, to compare it with the links of the
// panel.
func requestPath(r *web.Request) string {
	return strings.TrimSuffix(r.URL.EscapedPath(), "/")
}

func pageSlug(page Page) string { return strings.Trim(page.Slug(), "/") }

// pageCluster returns the slug of the cluster of page, or an empty string.
func pageCluster(page Page) string {
	if clustered, ok := page.(ClusteredPage); ok {
		return strings.Trim(clustered.Cluster(), "/")
	}
	return ""
}

// inKnownCluster reports whether an item belongs to a cluster of the panel. The navigation
// shows the cluster in the place of the item.
func (p *Panel) inKnownCluster(slug string) bool {
	_, ok := p.clusterMap[slug]
	return ok
}

func (p *Panel) buildNavigation(r *web.Request, user PanelUser, baseURL string) []wire.NavGroup {
	ctx := r.Context()
	currentPath := requestPath(r)
	var items []wire.NavItem

	for _, cluster := range p.clusters {
		if len(p.clusterItems(r, user, baseURL, cluster.Slug)) == 0 {
			continue
		}
		clusterURL := baseURL + "/" + cluster.Slug
		items = append(items, wire.NavItem{
			Label:  p.text(cluster.Title),
			URL:    clusterURL,
			Icon:   cluster.Icon,
			Group:  p.text(cluster.Group),
			Sort:   cluster.Sort,
			Active: pathWithin(currentPath, clusterURL),
		})
	}

	hasDashboard := false
	for _, page := range p.pages {
		if !page.CanAccess(ctx, user) {
			continue
		}
		hasDashboard = hasDashboard || pageSlug(page) == ""
		if !p.inKnownCluster(pageCluster(page)) {
			items = append(items, pageNavItem(ctx, page, baseURL, currentPath))
		}
	}
	if !hasDashboard {
		items = append(items, wire.NavItem{
			Label:  p.message("ui.dashboard", nil),
			URL:    baseURL,
			Icon:   "heroicon-o-home",
			Sort:   -1000,
			Active: currentPath == baseURL,
		})
	}

	for _, res := range p.resources {
		// The pages of a parent record link to the nested resources.
		if res.ParentSlug() == "" && !p.inKnownCluster(res.Cluster()) && res.CanAccess(ctx, user, AbilityViewAny, "") {
			items = append(items, resourceNavItem(ctx, res, baseURL, currentPath))
		}
	}

	for _, item := range p.navigationItems {
		item.Label = p.text(item.Label)
		item.Group = p.text(item.Group)
		item.Active = !item.External && item.URL != "" && strings.TrimSuffix(item.URL, "/") == currentPath
		items = append(items, item)
	}
	return p.groupNavigation(items)
}

// groupNavigation returns items in groups, in the order that Panel.NavigationGroups gives and
// then by name.
func (p *Panel) groupNavigation(items []wire.NavItem) []wire.NavGroup {
	configs := make(map[string]NavGroupConfig, len(p.navigationGroups))
	for label, config := range p.navigationGroups {
		configs[p.text(label)] = config
	}
	byName := make(map[string][]wire.NavItem)
	for _, item := range items {
		byName[item.Group] = append(byName[item.Group], item)
	}

	groups := make([]wire.NavGroup, 0, len(byName))
	for name, members := range byName {
		sortNavigation(members)
		group := wire.NavGroup{Group: name, Collapsible: name != "", Items: members}
		if config, ok := configs[name]; ok {
			group.Icon = config.Icon
			group.Collapsible = config.Collapsible
			group.Collapsed = config.Collapsed
		}
		groups = append(groups, group)
	}
	slices.SortFunc(groups, func(a, b wire.NavGroup) int {
		return cmp.Or(cmp.Compare(configs[a.Group].Sort, configs[b.Group].Sort), cmp.Compare(a.Group, b.Group))
	})
	return groups
}

func sortNavigation(items []wire.NavItem) {
	slices.SortStableFunc(items, func(a, b wire.NavItem) int { return cmp.Compare(a.Sort, b.Sort) })
}

func pageNavItem(ctx context.Context, page Page, baseURL, currentPath string) wire.NavItem {
	item := page.Navigation(ctx, baseURL)
	item.Active = strings.TrimSuffix(item.URL, "/") == currentPath
	return item
}

func resourceNavItem(ctx context.Context, res RegisteredResource, baseURL, currentPath string) wire.NavItem {
	item := res.Navigation(ctx, baseURL)
	item.Active = pathWithin(currentPath, item.URL)
	return item
}

// clusterItems returns the pages and resources of a cluster that user can open, in the
// order of the navigation. Nested resources are reached from their parent record.
func (p *Panel) clusterItems(r *web.Request, user PanelUser, baseURL, slug string) []wire.NavItem {
	ctx := r.Context()
	currentPath := requestPath(r)
	var items []wire.NavItem
	for _, page := range p.pages {
		if pageCluster(page) == slug && page.CanAccess(ctx, user) {
			items = append(items, pageNavItem(ctx, page, baseURL, currentPath))
		}
	}
	for _, res := range p.resources {
		if res.Cluster() == slug && res.ParentSlug() == "" && res.CanAccess(ctx, user, AbilityViewAny, "") {
			items = append(items, resourceNavItem(ctx, res, baseURL, currentPath))
		}
	}
	sortNavigation(items)
	return items
}

// buildActiveCluster returns the navigation of the cluster that the page of r belongs to.
func (p *Panel) buildActiveCluster(r *web.Request, user PanelUser, baseURL string) *wire.ClusterNav {
	for _, cluster := range p.clusters {
		if pathWithin(requestPath(r), baseURL+"/"+cluster.Slug) {
			return &wire.ClusterNav{
				Slug:  cluster.Slug,
				Title: p.text(cluster.Title),
				Items: p.clusterItems(r, user, baseURL, cluster.Slug),
			}
		}
	}
	return nil
}

// redirectToCluster opens the first page of a cluster, which has no page of its own.
func (p *Panel) redirectToCluster(r *web.Request, cluster Cluster) *web.Response {
	user, _ := CurrentUser(r.Context())
	tenant, _ := CurrentTenant(r.Context())
	items := p.clusterItems(r, user, p.activeBaseURL(tenant), cluster.Slug)
	if len(items) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.Redirect(items[0].URL)
}

// buildSubNavigation returns the links between the pages of one record. The pages of a nested
// resource show the links of the parent record.
func (p *Panel) buildSubNavigation(r *web.Request, user PanelUser) []wire.NavItem {
	ctx := r.Context()
	currentPath := requestPath(r)
	res, key := activeRecord(r)
	if res == nil {
		return nil
	}
	if parent := p.resourceMap[res.ParentSlug()]; parent != nil {
		res, key = parent, CurrentParentKey(ctx)
	}
	if key == "" {
		return nil
	}
	recordURL := p.recordURL(ctx, res, key)

	if custom, ok := res.RecordSubNavigation(ctx, key, recordURL); ok {
		for i := range custom {
			url := strings.TrimSuffix(custom[i].URL, "/")
			custom[i].Active = url != "" && (currentPath == url || (url != recordURL && pathWithin(currentPath, url)))
		}
		return custom
	}

	var items []wire.NavItem
	if res.CanAccess(ctx, user, AbilityView, key) {
		items = append(items, wire.NavItem{
			Label:  p.message("ui.view", nil),
			URL:    recordURL,
			Icon:   "heroicon-o-eye",
			Active: currentPath == recordURL,
		})
	}
	if res.CanAccess(ctx, user, AbilityUpdate, key) {
		items = append(items, wire.NavItem{
			Label:  p.message("ui.edit", nil),
			URL:    recordURL + "/edit",
			Icon:   "heroicon-o-pencil-square",
			Active: currentPath == recordURL+"/edit",
		})
	}
	childCtx := withParent(ctx, res.Slug(), key)
	for _, child := range p.resources {
		if child.ParentSlug() != res.Slug() || !child.CanAccess(childCtx, user, AbilityViewAny, "") {
			continue
		}
		item := child.Navigation(childCtx, "")
		item.URL = p.resourceBaseURL(childCtx, child)
		item.Active = pathWithin(currentPath, item.URL)
		items = append(items, item)
	}
	return items
}

// activeRecord returns the resource of the page that r requests, and the key of the record.
// The resource is nil for any other page, and the key is empty for an index or create page.
func activeRecord(r *web.Request) (RegisteredResource, string) {
	res, _ := r.Context().Value(ctxKeyResource).(RegisteredResource)
	if res != nil && res.IsSingular() {
		return res, res.SingularKey(r.Context())
	}
	return res, r.PathValue("record")
}

// buildBreadcrumbs returns the path from the panel to the page that r requests.
func (p *Panel) buildBreadcrumbs(r *web.Request, baseURL string) []wire.Breadcrumb {
	ctx := r.Context()
	crumbs := []wire.Breadcrumb{{Label: p.brandName, URL: baseURL}}
	addCluster := func(slug string) {
		if cluster, ok := p.clusterMap[slug]; ok {
			crumbs = append(crumbs, wire.Breadcrumb{Label: p.text(cluster.Title), URL: baseURL + "/" + cluster.Slug})
		}
	}

	if page, ok := ctx.Value(ctxKeyPage).(Page); ok {
		addCluster(pageCluster(page))
		return append(crumbs, wire.Breadcrumb{Label: page.Title(ctx)})
	}
	res, key := activeRecord(r)
	if res == nil {
		return nil
	}

	parent := p.resourceMap[res.ParentSlug()]
	cluster := res.Cluster()
	if cluster == "" && parent != nil {
		cluster = parent.Cluster()
	}
	addCluster(cluster)
	addResource := func(res RegisteredResource) {
		crumbs = append(crumbs, wire.Breadcrumb{Label: res.Navigation(ctx, baseURL).Label, URL: p.resourceBaseURL(ctx, res)})
	}
	addRecord := func(res RegisteredResource, key string) {
		label := cmp.Or(res.RecordTitle(ctx, key), key)
		crumbs = append(crumbs, wire.Breadcrumb{Label: label, URL: p.recordURL(ctx, res, key)})
	}
	if parent != nil {
		addResource(parent)
		addRecord(parent, CurrentParentKey(ctx))
	}
	addResource(res)
	if key != "" && !res.IsSingular() {
		addRecord(res, key)
	}
	// The last segment of the URL names the page. Other pages are the index or view page.
	switch currentPath := requestPath(r); {
	case key != "" && currentPath == p.recordURL(ctx, res, key)+"/edit":
		crumbs = append(crumbs, wire.Breadcrumb{Label: p.message("ui.edit", nil)})
	case key == "" && currentPath == p.resourceBaseURL(ctx, res)+"/create":
		crumbs = append(crumbs, wire.Breadcrumb{Label: p.message("ui.create", nil)})
	}
	crumbs[len(crumbs)-1].URL = "" // The current page needs no link.
	return crumbs
}
