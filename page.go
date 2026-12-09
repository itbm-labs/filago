package filago

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

const rootPageClaimKey = "_root"

func pageClaimKey(slug string) string {
	s := strings.Trim(slug, "/")
	if s == "" {
		return rootPageClaimKey
	}
	return s
}

func pageSlugFromClaim(claim string) string {
	if claim == rootPageClaimKey {
		return ""
	}
	return strings.Trim(claim, "/")
}

func signPageContextToken(r *web.Request, pageSlug, op string) string {
	p, ok := CurrentPanel(r.Context())
	if !ok || p.signer == nil {
		return ""
	}
	uid := ""
	if u, ok := CurrentUser(r.Context()); ok {
		uid = u.FilagoID()
	}
	tok, _ := p.signer.Sign(security.ContextClaims{
		PanelID:   p.id,
		TenantID:  CurrentTenantID(r.Context()),
		UserID:    uid,
		SessionID: CurrentSessionID(r.Context()),
		Page:      pageClaimKey(pageSlug),
		Operation: op,
	})
	return tok
}

func evaluatePageActionDescriptors(ctx context.Context, acts []*action.Action, op string) []wire.ActionDescriptor {
	if len(acts) == 0 {
		return nil
	}
	ec := schema.NewEvalContext(ctx)
	ec.Operation = op
	ec.TenantID = CurrentTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.ID()
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
	}
	if u, ok := CurrentUser(ctx); ok {
		ec.UserID = u.FilagoID()
	}
	out := make([]wire.ActionDescriptor, 0, len(acts))
	for _, a := range acts {
		if a == nil {
			continue
		}
		if desc, ok := a.Descriptor(ec); ok {
			out = append(out, desc)
		}
	}
	return out
}

func resolveActionSchemaByOp(acts []*action.Action, op string) (*schema.Blueprint, bool) {
	if len(acts) == 0 || op == "" {
		return nil, false
	}
	reg := action.NewRegistry(acts...)
	parts := strings.Split(op, ".")
	frames := make([]wire.MountFrame, 0, len(parts))
	for _, part := range parts {
		frames = append(frames, wire.MountFrame{Action: part})
	}
	if act, err := reg.Resolve(frames); err == nil && act.Schema != nil {
		return act.Schema, true
	}
	return nil, false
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

// InitialState provides initial hydrated form state for the page's schema.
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

func (p *CustomPageBuilder) Slug() string                   { return p.slug }
func (p *CustomPageBuilder) Cluster() string                { return p.cluster }
func (p *CustomPageBuilder) Title(_ context.Context) string { return p.title }
func (p *CustomPageBuilder) Actions() []*action.Action      { return p.actions }
func (p *CustomPageBuilder) FormSchema() *schema.Blueprint  { return p.schemaBP }
func (p *CustomPageBuilder) hasFormRoute() bool             { return p.schemaBP != nil || p.onSubmitFn != nil }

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

func (p *CustomPageBuilder) ResolvePageSchema(_ context.Context, op string) (*schema.Blueprint, map[string]any, error) {
	if op != "" && op != "page" && op != "create" && op != "edit" {
		if bp, ok := resolveActionSchemaByOp(p.actions, op); ok {
			return bp, make(map[string]any), nil
		}
	}
	if p.schemaBP == nil {
		return nil, nil, action.ErrActionNotFound
	}
	return p.schemaBP, make(map[string]any), nil
}

func (p *CustomPageBuilder) Handle(r *web.Request) *web.Response {
	props := inertia.Props{
		"title":     p.title,
		"component": p.component,
	}

	pageTok := signPageContextToken(r, p.slug, "page")
	if pageTok != "" {
		props["context_token"] = pageTok
	}

	if p.schemaBP != nil {
		state := make(map[string]any)
		if p.initialStateFn != nil {
			var err error
			state, err = p.initialStateFn(r)
			if err != nil {
				return web.Fail(err)
			}
		}
		ec := schema.NewEvalContext(r.Context())
		ec.Operation = "page"
		ec.State = schema.CloneState(state)
		ec.TenantID = CurrentTenantID(r.Context())
		if panel, ok := CurrentPanel(r.Context()); ok {
			ec.PanelID = panel.ID()
			ec.Locale = panel.locale
			ec.UploadStager = panel.uploadStager
			ec.Translate = panel.translateFunc()
			ec.LoadRelationshipOptions = panel.relationshipOptionsLoader()
		}
		if u, ok := CurrentUser(r.Context()); ok {
			ec.UserID = u.FilagoID()
		}
		payload, err := schema.Evaluate(p.schemaBP, ec, pageTok, 1)
		if err != nil {
			return web.Fail(err)
		}
		props["schema"] = payload
		props["submit_url"] = r.URL.Path
		props["method"] = "post"
		props["csrf_token"] = csrfToken(r)
	}

	if len(p.actions) > 0 {
		props["header_actions"] = evaluatePageActionDescriptors(r.Context(), p.actions, "page")
	}

	widgetFilters := map[string]any{"tenant_id": CurrentTenantID(r.Context())}
	if len(p.headerWidgets) > 0 {
		hw, err := widget.EvaluateAll(r.Context(), p.headerWidgets, widgetFilters)
		if err != nil {
			return web.Fail(err)
		}
		props["header_widgets"] = hw
	}
	if len(p.footerWidgets) > 0 {
		fw, err := widget.EvaluateAll(r.Context(), p.footerWidgets, widgetFilters)
		if err != nil {
			return web.Fail(err)
		}
		props["footer_widgets"] = fw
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

// HandleSubmit handles POST submissions for CustomPageBuilder pages configured with WithSchema / OnSubmit.
func (p *CustomPageBuilder) HandleSubmit(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !p.CanAccess(r.Context(), user) {
		return web.Abort(http.StatusForbidden)
	}

	incoming, err := decodeStateBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	panel, _ := CurrentPanel(r.Context())
	var stager schema.TempUploadStager
	if panel != nil {
		stager = panel.UploadStager()
	}

	filtered := incoming
	var committed []schema.CommittedUpload
	if p.schemaBP != nil {
		var existingState map[string]any
		if p.initialStateFn != nil {
			existingState, err = p.initialStateFn(r)
			if err != nil {
				return web.Fail(err)
			}
		}
		ec := schema.NewEvalContext(r.Context())
		ec.Operation = "page"
		ec.State = schema.CloneState(incoming)
		ec.TenantID = CurrentTenantID(r.Context())
		ec.UploadStager = stager
		if panel != nil {
			ec.PanelID = panel.ID()
			ec.Locale = panel.locale
			ec.Translate = panel.translateFunc()
			ec.LoadRelationshipOptions = panel.relationshipOptionsLoader()
		}
		if user != nil {
			ec.UserID = user.FilagoID()
		}

		allowed, errs := schema.ValidateAndCollectDehydratable(p.schemaBP, ec)
		if len(errs) > 0 {
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"errors":       errs,
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		filtered = filterAllowedState(ec.State, allowed)
		var uploadErrs map[string][]string
		committed, uploadErrs = schema.CommitUploadsWithExisting(r.Context(), p.schemaBP, stager, ec.UserID, filtered, existingState)
		if len(uploadErrs) > 0 {
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"errors":       uploadErrs,
			}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	if p.onSubmitFn != nil {
		if err := p.onSubmitFn(r, filtered); err != nil {
			schema.CleanupCommittedUploads(r.Context(), stager, committed)
			return web.JSON(map[string]any{
				"wire_version": wire.Version,
				"error":        err.Error(),
			}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	if panel != nil && panel.broadcaster != nil {
		panel.broadcaster.SendFlash(r, notify.Success("Saved successfully").Build())
	}
	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"ok":           true,
			"state":        filtered,
		})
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
func (d *DashboardPage) Title(_ context.Context) string   { return d.title }
func (d *DashboardPage) CanAccess(ctx context.Context, user PanelUser) bool {
	if d.canAccessFn != nil {
		return d.canAccessFn(ctx, user)
	}
	return true
}

func (d *DashboardPage) ResolvePageSchema(_ context.Context, op string) (*schema.Blueprint, map[string]any, error) {
	if op != "" && op != "filters" && op != "page" {
		if bp, ok := resolveActionSchemaByOp(d.actions, op); ok {
			return bp, make(map[string]any), nil
		}
	}
	if d.filtersSchema == nil {
		return nil, nil, action.ErrActionNotFound
	}
	return d.filtersSchema, make(map[string]any), nil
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
	tid := CurrentTenantID(r.Context())
	if tid != "" {
		filters["tenant_id"] = tid
	}

	panelChannel := ""
	if panel, ok := CurrentPanel(r.Context()); ok {
		panelChannel = notify.PanelChannel(panel.ID(), tid)
	}

	props, err := widget.BuildInertiaPropsWithLive(r.Context(), d.widgets, filters, panelChannel)
	if err != nil {
		return web.Fail(err)
	}
	props["title"] = d.title

	pageTok := signPageContextToken(r, d.slug, "filters")
	if pageTok != "" {
		props["context_token"] = pageTok
	}

	if d.filtersSchema != nil {
		ec := schema.NewEvalContext(r.Context())
		ec.Operation = "filters"
		ec.TenantID = tid
		ec.State = filters
		if panel, ok := CurrentPanel(r.Context()); ok {
			ec.PanelID = panel.ID()
			ec.Locale = panel.locale
			ec.UploadStager = panel.uploadStager
			ec.Translate = panel.translateFunc()
			ec.LoadRelationshipOptions = panel.relationshipOptionsLoader()
		}
		if u, ok := CurrentUser(r.Context()); ok {
			ec.UserID = u.FilagoID()
		}
		if payload, err := schema.Evaluate(d.filtersSchema, ec, pageTok, 1); err == nil {
			props["filters_schema"] = payload
		}
	}

	if len(d.actions) > 0 {
		props["header_actions"] = evaluatePageActionDescriptors(r.Context(), d.actions, "dashboard")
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
