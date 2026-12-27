package filago

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// pageActionDescriptors returns the descriptors of the actions that the user can see.
func pageActionDescriptors(ctx context.Context, actions []*action.Action, op string) []wire.ActionDescriptor {
	return action.NewRegistry(actions...).Descriptors(newEvalContext(ctx, op), func(*action.Action) bool { return true })
}

// CustomPageBuilder simplifies registering custom Inertia pages inside a Panel,
// with optional reactive forms, form submission handling, lazy header actions,
// and header/footer widgets.
type CustomPageBuilder struct {
	slug           string
	title          string
	component      string
	icon           string
	group          string
	cluster        string
	sort           int
	canAccess      func(ctx context.Context, user PanelUser) bool
	propsFn        func(r *web.Request) (inertia.Props, error)
	schemaBP       *schema.Blueprint
	initialStateFn func(r *web.Request) (map[string]any, error)
	onSubmitFn     func(r *web.Request, state map[string]any) error
	actions        []*action.Action
	headerWidgets  []widget.Widget
	footerWidgets  []widget.Widget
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

// WithSchema attaches an immutable reactive form/infolist schema.Blueprint to the page.
func (p *CustomPageBuilder) WithSchema(bp *schema.Blueprint) *CustomPageBuilder {
	p.schemaBP = bp
	return p
}

// InitialState sets the function that returns the values that the form starts with. The page and
// the requests of its live fields call it, so do not use the URL of the request in it.
func (p *CustomPageBuilder) InitialState(fn func(r *web.Request) (map[string]any, error)) *CustomPageBuilder {
	p.initialStateFn = fn
	return p
}

// OnSubmit configures the server-side handler executed after validating and committing
// uploads on POST requests to the custom page route.
func (p *CustomPageBuilder) OnSubmit(fn func(r *web.Request, state map[string]any) error) *CustomPageBuilder {
	p.onSubmitFn = fn
	return p
}

// WithActions registers lazy header/modal Actions exposed on the custom page.
func (p *CustomPageBuilder) WithActions(acts ...*action.Action) *CustomPageBuilder {
	p.actions = append(p.actions, acts...)
	return p
}

// HeaderWidgets registers widgets displayed above the custom page content.
func (p *CustomPageBuilder) HeaderWidgets(widgets ...widget.Widget) *CustomPageBuilder {
	p.headerWidgets = append(p.headerWidgets, widgets...)
	return p
}

// FooterWidgets registers widgets displayed below the custom page content.
func (p *CustomPageBuilder) FooterWidgets(widgets ...widget.Widget) *CustomPageBuilder {
	p.footerWidgets = append(p.footerWidgets, widgets...)
	return p
}

func (p *CustomPageBuilder) Slug() string                  { return p.slug }
func (p *CustomPageBuilder) Cluster() string               { return p.cluster }
func (p *CustomPageBuilder) Actions() []*action.Action     { return p.actions }
func (p *CustomPageBuilder) FormSchema() *schema.Blueprint { return p.schemaBP }
func (p *CustomPageBuilder) hasFormRoute() bool            { return p.schemaBP != nil || p.onSubmitFn != nil }

// Title returns the title in the language of the panel.
func (p *CustomPageBuilder) Title(ctx context.Context) string {
	panel, _ := CurrentPanel(ctx)
	return panel.text(p.title)
}

func (p *CustomPageBuilder) Navigation(ctx context.Context, basePath string) wire.NavItem {
	panel, _ := CurrentPanel(ctx)
	url := basePath
	if p.cluster != "" {
		url += "/" + p.cluster
	}
	if p.slug != "" {
		url += "/" + p.slug
	}
	return wire.NavItem{
		Label: p.Title(ctx),
		URL:   url,
		Icon:  p.icon,
		Group: panel.text(p.group),
		Sort:  p.sort,
	}
}

func (p *CustomPageBuilder) CanAccess(ctx context.Context, user PanelUser) bool {
	return p.canAccess == nil || p.canAccess(ctx, user)
}

// ResolvePageSchema returns the form of the page and the values that it starts with.
func (p *CustomPageBuilder) ResolvePageSchema(r *web.Request, _ string) (*schema.Blueprint, map[string]any, error) {
	if p.schemaBP == nil {
		return nil, nil, errPageNotFound
	}
	state, err := p.savedState(r)
	return p.schemaBP, state, err
}

// savedState returns the values that the form starts with.
func (p *CustomPageBuilder) savedState(r *web.Request) (map[string]any, error) {
	if p.initialStateFn == nil {
		return make(map[string]any), nil
	}
	return p.initialStateFn(r)
}

func (p *CustomPageBuilder) Handle(r *web.Request) *web.Response {
	ctx := r.Context()
	props := inertia.Props{
		"title":     p.Title(ctx),
		"component": p.component,
	}
	token, err := signPageToken(ctx, p, "page")
	if err != nil {
		return web.Fail(err)
	}
	if token != "" {
		props["context_token"] = token
	}

	if p.schemaBP != nil {
		state, err := p.savedState(r)
		if err != nil {
			return failureResponse(r, err)
		}
		ec := newEvalContext(ctx, "page")
		ec.State = schema.CloneState(state)
		payload, err := schema.Evaluate(p.schemaBP, ec, token, 1)
		if err != nil {
			return web.Fail(err)
		}
		props["schema"] = payload
		props["submit_url"] = r.URL.Path
		props["method"] = "post"
		props["csrf_token"] = csrfToken(r)
	}
	if len(p.actions) > 0 {
		props["header_actions"] = pageActionDescriptors(ctx, p.actions, "page")
	}

	filters := map[string]any{"tenant_id": CurrentTenantID(ctx)}
	for name, widgets := range map[string][]widget.Widget{"header_widgets": p.headerWidgets, "footer_widgets": p.footerWidgets} {
		if len(widgets) == 0 {
			continue
		}
		if props[name], err = widget.EvaluateAll(ctx, widgets, filters); err != nil {
			return web.Fail(err)
		}
	}

	if p.propsFn != nil {
		extra, err := p.propsFn(r)
		if err != nil {
			return failureResponse(r, err)
		}
		maps.Copy(props, extra)
	}
	return inertia.Render(p.component, props)
}

// HandleSubmit validates the form of the page, and gives the values to OnSubmit.
func (p *CustomPageBuilder) HandleSubmit(r *web.Request) *web.Response {
	body, err := decodeFormBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	ec := newEvalContext(r.Context(), "page")
	ec.State = body.State
	if ec.StoredState, err = p.savedState(r); err != nil {
		return failureResponse(r, err)
	}
	if res := saveForm(r, p.schemaBP, ec, func(state map[string]any) error {
		if p.onSubmitFn == nil {
			return nil
		}
		return p.onSubmitFn(r, state)
	}); res != nil {
		return res
	}

	panel, _ := CurrentPanel(r.Context())
	panel.flashSuccess(r, "messages.saved")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "ok": true})
	}
	return web.Redirect(r.URL.Path)
}

// DashboardPage renders a customizable Dashboard with concurrent Widgets, optional
// HasFiltersForm, and optional lazy header Actions.
type DashboardPage struct {
	slug          string
	title         string
	icon          string
	widgets       []widget.Widget
	filtersSchema *schema.Blueprint
	actions       []*action.Action
	canAccessFn   func(ctx context.Context, user PanelUser) bool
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

// WithActions registers lazy header/modal Actions exposed on the DashboardPage.
func (d *DashboardPage) WithActions(acts ...*action.Action) *DashboardPage {
	d.actions = append(d.actions, acts...)
	return d
}

// WithCanAccess configures a custom authorization callback for accessing this DashboardPage.
func (d *DashboardPage) WithCanAccess(fn func(ctx context.Context, user PanelUser) bool) *DashboardPage {
	d.canAccessFn = fn
	return d
}

func (d *DashboardPage) FiltersSchema() *schema.Blueprint { return d.filtersSchema }
func (d *DashboardPage) Actions() []*action.Action        { return d.actions }
func (d *DashboardPage) Slug() string                     { return d.slug }
func (d *DashboardPage) CanAccess(ctx context.Context, user PanelUser) bool {
	return d.canAccessFn == nil || d.canAccessFn(ctx, user)
}

// ResolvePageSchema returns the filter form of the dashboard.
func (d *DashboardPage) ResolvePageSchema(*web.Request, string) (*schema.Blueprint, map[string]any, error) {
	if d.filtersSchema == nil {
		return nil, nil, errPageNotFound
	}
	return d.filtersSchema, make(map[string]any), nil
}

// Title returns the title in the language of the panel.
func (d *DashboardPage) Title(ctx context.Context) string {
	panel, _ := CurrentPanel(ctx)
	return panel.text(d.title)
}

func (d *DashboardPage) Navigation(ctx context.Context, basePath string) wire.NavItem {
	url := basePath
	if d.slug != "" {
		url += "/" + d.slug
	}
	return wire.NavItem{
		Label: d.Title(ctx),
		URL:   url,
		Icon:  d.icon,
		Sort:  -100,
	}
}

func (d *DashboardPage) Handle(r *web.Request) *web.Response {
	ctx := r.Context()
	filters := dashboardFilters(r)
	token, err := signPageToken(ctx, d, "filters")
	if err != nil {
		return web.Fail(err)
	}

	var filtersPayload *wire.SchemaPayload
	if d.filtersSchema != nil {
		ec := newEvalContext(ctx, "filters")
		ec.State = filters
		payload, err := schema.Evaluate(d.filtersSchema, ec, token, 1)
		if err != nil {
			return web.Fail(err)
		}
		filtersPayload = &payload
		filters = schema.CloneState(payload.State) // The state includes the default values.
		// The client sends an empty value to clear a filter that has a default value.
		maps.DeleteFunc(filters, func(_ string, value any) bool { return value == "" })
	}

	tid := CurrentTenantID(ctx)
	if tid != "" {
		filters["tenant_id"] = tid
	}
	panelChannel := ""
	if panel, ok := CurrentPanel(ctx); ok {
		panelChannel = notify.PanelChannel(panel.ID(), tid)
	}
	props := widget.BuildInertiaProps(ctx, d.widgets, filters, panelChannel)
	props["title"] = d.Title(ctx)
	if token != "" {
		props["context_token"] = token
	}
	if filtersPayload != nil {
		props["filters_schema"] = *filtersPayload
	}
	if len(d.actions) > 0 {
		props["header_actions"] = pageActionDescriptors(ctx, d.actions, "dashboard")
	}
	return inertia.Render("Filago/Dashboard", props)
}

func (p *Panel) handleDefaultDashboard(r *web.Request) *web.Response {
	return NewDashboard(p.message("ui.dashboard", nil), p.widgets...).Handle(r)
}

// dashboardFilters returns the filter values in the query string. The client sends a value
// that is not text, such as a list, as JSON.
func dashboardFilters(r *web.Request) map[string]any {
	filters := make(map[string]any)
	for key, values := range r.URL.Query() {
		switch {
		case key == "tenant_id": // Only the server sets the tenant.
		case len(values) > 1:
			filters[key] = values
		default:
			filters[key] = values[0]
			if strings.HasPrefix(values[0], "[") || strings.HasPrefix(values[0], "{") {
				var decoded any
				if json.Unmarshal([]byte(values[0]), &decoded) == nil {
					filters[key] = decoded
				}
			}
		}
	}
	return filters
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
	if r.HasSession() {
		params = table.MergeSessionPreferences(bp, table.NewRequestSessionStore(r), "standalone", params)
	}
	if params.EvalContext == nil {
		params.EvalContext = newEvalContext(r.Context(), "table")
	}
	return table.Execute(r.Context(), bp, repo, params)
}

// RenderSchema evaluates a standalone schema.Blueprint against initialState and returns
// a wire.SchemaPayload ready for any ordinary Laravel Go Inertia handler.
func RenderSchema(r *web.Request, bp *schema.Blueprint, initialState map[string]any, contextToken string) (wire.SchemaPayload, error) {
	ec := newEvalContext(r.Context(), "")
	ec.State = schema.CloneState(initialState)
	return schema.Evaluate(bp, ec, contextToken, 1)
}
