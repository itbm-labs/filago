package filago

import (
	"context"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// CustomPageBuilder simplifies registering custom Inertia pages inside a Panel.
type CustomPageBuilder struct {
	slug      string
	title     string
	component string
	icon      string
	group     string
	cluster   string
	sort      int
	canAccess func(ctx context.Context, user PanelUser) bool
	propsFn   func(r *web.Request) (inertia.Props, error)
}

// NewPage creates a CustomPageBuilder rendering component (default "Filago/CustomPage").
func NewPage(slug, title string) *CustomPageBuilder {
	return &CustomPageBuilder{
		slug:      strings.Trim(slug, "/"),
		title:     title,
		component: "Filago/CustomPage",
	}
}

func (p *CustomPageBuilder) Component(name string) *CustomPageBuilder { p.component = name; return p }
func (p *CustomPageBuilder) Icon(icon string) *CustomPageBuilder      { p.icon = icon; return p }
func (p *CustomPageBuilder) Group(group string) *CustomPageBuilder    { p.group = group; return p }
func (p *CustomPageBuilder) ClusterSlug(slug string) *CustomPageBuilder {
	p.cluster = strings.Trim(slug, "/")
	return p
}
func (p *CustomPageBuilder) Sort(n int) *CustomPageBuilder { p.sort = n; return p }
func (p *CustomPageBuilder) Authorize(fn func(ctx context.Context, user PanelUser) bool) *CustomPageBuilder {
	p.canAccess = fn
	return p
}
func (p *CustomPageBuilder) Props(fn func(r *web.Request) (inertia.Props, error)) *CustomPageBuilder {
	p.propsFn = fn
	return p
}

func (p *CustomPageBuilder) Slug() string                   { return p.slug }
func (p *CustomPageBuilder) Cluster() string                { return p.cluster }
func (p *CustomPageBuilder) Title(_ context.Context) string { return p.title }

func (p *CustomPageBuilder) Navigation(_ context.Context, basePath string) wire.NavItem {
	url := basePath
	if p.cluster != "" {
		url += "/" + p.cluster
	}
	if p.slug != "" {
		url += "/" + p.slug
	}
	return wire.NavItem{
		Label: p.title,
		URL:   url,
		Icon:  p.icon,
		Group: p.group,
		Sort:  p.sort,
	}
}

func (p *CustomPageBuilder) CanAccess(ctx context.Context, user PanelUser) bool {
	if p.canAccess == nil {
		return true
	}
	return p.canAccess(ctx, user)
}

func (p *CustomPageBuilder) Handle(r *web.Request) *web.Response {
	props := inertia.Props{
		"title":     p.title,
		"component": p.component,
	}
	if p.propsFn != nil {
		extra, err := p.propsFn(r)
		if err != nil {
			return web.Fail(err)
		}
		for k, v := range extra {
			props[k] = v
		}
	}
	return inertia.Render(p.component, props)
}

// DashboardPage renders a customizable Dashboard with concurrent Widgets and optional HasFiltersForm.
type DashboardPage struct {
	slug          string
	title         string
	icon          string
	widgets       []widget.Widget
	filtersSchema *schema.Blueprint
}

// NewDashboard constructs a customizable DashboardPage (mounted at panel root "" by default).
func NewDashboard(title string, widgets ...widget.Widget) *DashboardPage {
	return &DashboardPage{
		slug:    "",
		title:   title,
		icon:    "heroicon-o-home",
		widgets: widgets,
	}
}

func (d *DashboardPage) WithSlug(slug string) *DashboardPage {
	d.slug = strings.Trim(slug, "/")
	return d
}

func (d *DashboardPage) WithFiltersSchema(bp *schema.Blueprint) *DashboardPage {
	d.filtersSchema = bp
	return d
}

func (d *DashboardPage) FiltersSchema() *schema.Blueprint { return d.filtersSchema }
func (d *DashboardPage) Slug() string                     { return d.slug }
func (d *DashboardPage) Title(_ context.Context) string   { return d.title }
func (d *DashboardPage) CanAccess(_ context.Context, _ PanelUser) bool {
	return true
}

func (d *DashboardPage) Navigation(_ context.Context, basePath string) wire.NavItem {
	url := basePath
	if d.slug != "" {
		url += "/" + d.slug
	}
	return wire.NavItem{
		Label: d.title,
		URL:   url,
		Icon:  d.icon,
		Sort:  -100,
	}
}

func (d *DashboardPage) Handle(r *web.Request) *web.Response {
	filters := extractDashboardFilters(r)
	if tid := CurrentTenantID(r.Context()); tid != "" {
		filters["tenant_id"] = tid
	}

	props, err := widget.BuildInertiaProps(r.Context(), d.widgets, filters)
	if err != nil {
		return web.Fail(err)
	}
	props["title"] = d.title

	if d.filtersSchema != nil {
		ec := schema.NewEvalContext(r.Context())
		ec.TenantID = CurrentTenantID(r.Context())
		ec.State = filters
		if payload, err := schema.Evaluate(d.filtersSchema, ec, "", 1); err == nil {
			props["filters_schema"] = payload
		}
	}

	return inertia.Render("Filago/Dashboard", props)
}

func extractDashboardFilters(r *web.Request) map[string]any {
	out := make(map[string]any)
	for k, vals := range r.URL.Query() {
		if len(vals) == 1 {
			out[k] = vals[0]
		} else if len(vals) > 1 {
			out[k] = vals
		}
	}
	return out
}

// -----------------------------------------------------------------------------
// Standalone Render Helpers (use Tables & Schemas outside a Filago Panel)
// -----------------------------------------------------------------------------

// RenderTable executes a standalone table.Blueprint against repo and returns a
// wire.TablePayload ready for any ordinary Laravel Go Inertia handler.
func RenderTable[T any](r *web.Request, bp *table.Blueprint, repo data.Repository[T], opts ...table.RequestParams) (wire.TablePayload, error) {
	var params table.RequestParams
	if len(opts) > 0 {
		params = opts[0]
	}
	params = parseTableQueryParams(r, params)
	if bp.PersistSession() && r != nil && r.HasSession() {
		params = table.MergeSessionPreferences(bp, table.NewRequestSessionStore(r), "standalone", params, len(r.URL.RawQuery) > 0)
	}
	return table.Execute(r.Context(), bp, repo, params)
}

// RenderSchema evaluates a standalone schema.Blueprint against initialState and returns
// a wire.SchemaPayload ready for any ordinary Laravel Go Inertia handler.
func RenderSchema(r *web.Request, bp *schema.Blueprint, initialState map[string]any, contextToken string) (wire.SchemaPayload, error) {
	ec := schema.NewEvalContext(r.Context())
	ec.State = schema.CloneState(initialState)
	if u, ok := CurrentUser(r.Context()); ok {
		ec.UserID = u.FilagoID()
	}
	ec.TenantID = CurrentTenantID(r.Context())
	return schema.Evaluate(bp, ec, contextToken, 1)
}
