package filago

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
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

// Resource[T] is implemented by host application resources and wrapped via BindResource(res).
type Resource[T any] interface {
	Slug() string
	Repository() data.Repository[T]

	// Blueprint builders called once at BindResource / Panel boot (resulting AST is immutable).
	Form(b *schema.Builder[T]) *schema.Blueprint
	Infolist(b *schema.Builder[T]) *schema.Blueprint
	Table(b *table.Builder[T]) *table.Blueprint

	// Optional extensions provided with defaults via BaseResource[T].
	IsScopedToTenant() bool
	Tabs() []table.Tab[T]
	RelationManagers() []RegisteredRelationManager
	HeaderWidgets(page string) []widget.Widget
	FooterWidgets(page string) []widget.Widget
	Hooks() LifecycleHooks[T]
	Policy() ResourcePolicy[T]
}

// Optional resource extension interfaces detected automatically by BindResource.

// NamedResource customizes navigation label, group, icon, sort order, and dynamic badge.
type NamedResource interface {
	NavLabel() string
	NavIcon() string
	NavGroup() string
	NavSort() int
	NavBadge(ctx context.Context) *wire.NavBadge
}

// ClusteredResource assigns a Resource to a Cluster URL prefix and sub-navigation bar.
type ClusteredResource interface {
	ClusterSlug() string
}

// NestedResource mounts a child Resource beneath a parent Resource (`/{parent}/{parentRecord}/{slug}`).
type NestedResource interface {
	ParentResourceSlug() string
}

// ParentScopedResource is optionally implemented by NestedResource to tell
// Filago which child column stores the parent record key. When set, every
// nested CRUD/query path is automatically scoped to the active parent.
type ParentScopedResource interface {
	ParentForeignKey() string
}

// SingularResource marks a single-record Resource without an Index route.
type SingularResource interface {
	Singular() bool
	SingularRecordKey(ctx context.Context) string
}

// ModalResource runs Create/Edit/View inside Action modals over the Index table (ManageRecords mode).
type ModalResource interface {
	SimpleModalMode() bool
}

// GlobalSearchableResource customizes Cmd+K search titles and detail badges for T.
type GlobalSearchableResource[T any] interface {
	GlobalSearchTitle(record T) string
	GlobalSearchDetails(record T) map[string]string
}

// ActionableResource registers custom header, row, bulk, and nested form modal actions.
type ActionableResource[T any] interface {
	Actions() []*action.Action
}

// LifecycleHooks defines all Filament v5 CRUD lifecycle interception points for T.
type LifecycleHooks[T any] struct {
	MutateFormDataBeforeFill   func(ctx context.Context, record T, state map[string]any) (map[string]any, error)
	MutateFormDataBeforeCreate func(ctx context.Context, state map[string]any) (map[string]any, error)
	BeforeCreate               func(ctx context.Context, record *T) error
	AfterCreate                func(ctx context.Context, record T) error
	MutateFormDataBeforeSave   func(ctx context.Context, record T, state map[string]any) (map[string]any, error)
	BeforeSave                 func(ctx context.Context, record *T) error
	AfterSave                  func(ctx context.Context, record T) error
	BeforeDelete               func(ctx context.Context, record T) error
	AfterDelete                func(ctx context.Context, record T) error
}

// ResourcePolicy enforces authorization across routes, nav items, inline cells, actions, and search.
type ResourcePolicy[T any] interface {
	ViewAny(ctx context.Context, user PanelUser) bool
	View(ctx context.Context, user PanelUser, record T) bool
	Create(ctx context.Context, user PanelUser) bool
	Update(ctx context.Context, user PanelUser, record T) bool
	Delete(ctx context.Context, user PanelUser, record T) bool
	Restore(ctx context.Context, user PanelUser, record T) bool
	ForceDelete(ctx context.Context, user PanelUser, record T) bool
	Reorder(ctx context.Context, user PanelUser) bool
}

// AllowAllPolicy is the default permissive ResourcePolicy[T] embedded by BaseResource[T].
type AllowAllPolicy[T any] struct{}

func (AllowAllPolicy[T]) ViewAny(context.Context, PanelUser) bool        { return true }
func (AllowAllPolicy[T]) View(context.Context, PanelUser, T) bool        { return true }
func (AllowAllPolicy[T]) Create(context.Context, PanelUser) bool         { return true }
func (AllowAllPolicy[T]) Update(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Delete(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Restore(context.Context, PanelUser, T) bool     { return true }
func (AllowAllPolicy[T]) ForceDelete(context.Context, PanelUser, T) bool { return true }
func (AllowAllPolicy[T]) Reorder(context.Context, PanelUser) bool        { return true }

// AbilityPolicy bridges Laravel Go's go.laravel.com/auth.Ability[U] functions to ResourcePolicy[T].
type AbilityPolicy[U any, T any] struct {
	UnwrapUser    func(user PanelUser) *U
	ViewAnyFn     func() auth.Ability[U]
	ViewFn        func(record T) auth.Ability[U]
	CreateFn      func() auth.Ability[U]
	UpdateFn      func(record T) auth.Ability[U]
	DeleteFn      func(record T) auth.Ability[U]
	RestoreFn     func(record T) auth.Ability[U]
	ForceDeleteFn func(record T) auth.Ability[U]
	ReorderFn     func() auth.Ability[U]
}

func (p AbilityPolicy[U, T]) check(ctx context.Context, user PanelUser, ab auth.Ability[U]) bool {
	if ab == nil {
		return true
	}
	if p.UnwrapUser == nil {
		return false
	}
	u := p.UnwrapUser(user)
	if u == nil {
		return false
	}
	ok, err := auth.Allows(ctx, u, ab)
	return err == nil && ok
}

func (p AbilityPolicy[U, T]) ViewAny(ctx context.Context, u PanelUser) bool {
	if p.ViewAnyFn == nil {
		return true
	}
	return p.check(ctx, u, p.ViewAnyFn())
}
func (p AbilityPolicy[U, T]) View(ctx context.Context, u PanelUser, r T) bool {
	if p.ViewFn == nil {
		return true
	}
	return p.check(ctx, u, p.ViewFn(r))
}
func (p AbilityPolicy[U, T]) Create(ctx context.Context, u PanelUser) bool {
	if p.CreateFn == nil {
		return true
	}
	return p.check(ctx, u, p.CreateFn())
}
func (p AbilityPolicy[U, T]) Update(ctx context.Context, u PanelUser, r T) bool {
	if p.UpdateFn == nil {
		return true
	}
	return p.check(ctx, u, p.UpdateFn(r))
}
func (p AbilityPolicy[U, T]) Delete(ctx context.Context, u PanelUser, r T) bool {
	if p.DeleteFn == nil {
		return true
	}
	return p.check(ctx, u, p.DeleteFn(r))
}
func (p AbilityPolicy[U, T]) Restore(ctx context.Context, u PanelUser, r T) bool {
	if p.RestoreFn == nil {
		return true
	}
	return p.check(ctx, u, p.RestoreFn(r))
}
func (p AbilityPolicy[U, T]) ForceDelete(ctx context.Context, u PanelUser, r T) bool {
	if p.ForceDeleteFn == nil {
		return true
	}
	return p.check(ctx, u, p.ForceDeleteFn(r))
}
func (p AbilityPolicy[U, T]) Reorder(ctx context.Context, u PanelUser) bool {
	if p.ReorderFn == nil {
		return true
	}
	return p.check(ctx, u, p.ReorderFn())
}

// BaseResource[T] provides sensible defaults so concrete resources only override what they need.
type BaseResource[T any] struct{}

func (BaseResource[T]) Form(*schema.Builder[T]) *schema.Blueprint     { return schema.NewBlueprint() }
func (BaseResource[T]) Infolist(*schema.Builder[T]) *schema.Blueprint { return nil }
func (BaseResource[T]) Table(b *table.Builder[T]) *table.Blueprint    { return b.Build() }
func (BaseResource[T]) IsScopedToTenant() bool                        { return true }
func (BaseResource[T]) Tabs() []table.Tab[T]                          { return nil }
func (BaseResource[T]) RelationManagers() []RegisteredRelationManager { return nil }
func (BaseResource[T]) HeaderWidgets(string) []widget.Widget          { return nil }
func (BaseResource[T]) FooterWidgets(string) []widget.Widget          { return nil }
func (BaseResource[T]) Hooks() LifecycleHooks[T]                      { return LifecycleHooks[T]{} }
func (BaseResource[T]) Policy() ResourcePolicy[T]                     { return AllowAllPolicy[T]{} }

// boundResource is the type-erased immutable runtime adapter created by BindResource[T].
type boundResource[T any] struct {
	res        Resource[T]
	slug       string
	cluster    string
	parentSlug string
	parentFK   string
	singular   bool
	modalMode  bool

	accessor       data.FieldAccessor[T]
	formBP         *schema.Blueprint
	infolistBP     *schema.Blueprint
	tableBP        *table.Blueprint
	actionRegistry *action.Registry
	relations      map[string]RegisteredRelationManager
}

// BindResource compiles a generic Resource[T] into an immutable, race-free RegisteredResource.
func BindResource[T any](res Resource[T]) RegisteredResource {
	slug := strings.Trim(res.Slug(), "/")
	b := &boundResource[T]{
		res:            res,
		slug:           slug,
		accessor:       data.CompileAccessor[T](),
		actionRegistry: action.NewRegistry(),
		relations:      make(map[string]RegisteredRelationManager),
	}

	if cr, ok := res.(ClusteredResource); ok {
		b.cluster = strings.Trim(cr.ClusterSlug(), "/")
	}
	if nr, ok := res.(NestedResource); ok {
		b.parentSlug = strings.Trim(nr.ParentResourceSlug(), "/")
	}
	if pr, ok := res.(ParentScopedResource); ok {
		b.parentFK = strings.TrimSpace(pr.ParentForeignKey())
	}
	if sr, ok := res.(SingularResource); ok {
		b.singular = sr.Singular()
	}
	if mr, ok := res.(ModalResource); ok {
		b.modalMode = mr.SimpleModalMode()
	}

	// Build immutable AST Blueprints ONCE at bind/boot time (zero request-time mutation).
	b.formBP = res.Form(schema.NewBuilder[T]())
	b.infolistBP = res.Infolist(schema.NewBuilder[T]())

	tblBuilder := table.NewBuilder[T](slug + "_index")
	if tabs := res.Tabs(); len(tabs) > 0 {
		tblBuilder.Tabs(tabs...)
	}
	b.tableBP = res.Table(tblBuilder)

	for _, rm := range res.RelationManagers() {
		if rm != nil {
			b.relations[rm.Key()] = rm
		}
	}

	b.registerBuiltInActions()
	if ar, ok := res.(ActionableResource[T]); ok {
		b.actionRegistry.Add(ar.Actions()...)
	}

	return b
}

func (b *boundResource[T]) registerBuiltInActions() {
	b.actionRegistry.Add(
		action.DeleteAction().
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				return b.CanAccess(ec.Ctx, u, "delete", ec.RecordKey)
			}).
			WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				tid := b.scopedTenantID(ec.Ctx)
				if err := b.deleteRecord(ec.Ctx, ec.RecordKey, tid); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Record deleted").Build(),
				), nil
			}),
		action.RestoreAction().
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				return b.CanAccess(ec.Ctx, u, "restore", ec.RecordKey)
			}).
			WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				if err := b.repository(ec.Ctx).Restore(ec.Ctx, ec.RecordKey, b.scopedTenantID(ec.Ctx)); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Record restored").Build(),
				), nil
			}),
		action.ForceDeleteAction().
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				return b.CanAccess(ec.Ctx, u, "forceDelete", ec.RecordKey)
			}).
			WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				if err := b.repository(ec.Ctx).ForceDelete(ec.Ctx, ec.RecordKey, b.scopedTenantID(ec.Ctx)); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Record permanently deleted").Build(),
				), nil
			}),
	)

	// In Simple (Modal) Resources mode, register Create & Edit modal actions over the Index table.
	if b.modalMode {
		b.actionRegistry.Add(
			action.CreateAction().
				WithSchema(b.formBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					u, ok := CurrentUser(ec.Ctx)
					return ok && b.policy().Create(ec.Ctx, u)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					if err := b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
						_, err := b.createFromState(txCtx, formData)
						return err
					}); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("table").WithNotification(
						notify.Success("Created successfully").Build(),
					), nil
				}),
			action.EditAction().
				WithSchema(b.formBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					u, ok := CurrentUser(ec.Ctx)
					return ok && b.CanAccess(ec.Ctx, u, "update", ec.RecordKey)
				}).
				WithFillForm(func(ec *schema.EvalContext) (map[string]any, error) {
					rec, err := b.repository(ec.Ctx).Find(ec.Ctx, ec.RecordKey, b.scopedTenantID(ec.Ctx))
					if err != nil {
						return nil, err
					}
					return b.hydrateRecord(ec.Ctx, rec)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					if err := b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
						_, err := b.updateFromState(txCtx, ec.RecordKey, formData)
						return err
					}); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("table").WithNotification(
						notify.Success("Saved changes").Build(),
					), nil
				}),
		)
	}
}

func (b *boundResource[T]) Slug() string       { return b.slug }
func (b *boundResource[T]) Cluster() string    { return b.cluster }
func (b *boundResource[T]) ParentSlug() string { return b.parentSlug }
func (b *boundResource[T]) IsSingular() bool   { return b.singular }

func (b *boundResource[T]) policy() ResourcePolicy[T] {
	if p := b.res.Policy(); p != nil {
		return p
	}
	return AllowAllPolicy[T]{}
}

func (b *boundResource[T]) scopedTenantID(ctx context.Context) string {
	if !b.res.IsScopedToTenant() {
		return ""
	}
	return CurrentTenantID(ctx)
}

// repository returns the base repository, or a parent-scoped wrapper when the
// resource is nested and the router resolved an active parent record.
func (b *boundResource[T]) repository(ctx context.Context) data.Repository[T] {
	if b == nil {
		return nil
	}
	base := b.res.Repository()
	if b.parentSlug == "" || b.parentFK == "" {
		return base
	}
	parentKey := CurrentParentKey(ctx)
	if parentKey == "" {
		return base
	}
	return &parentScopedRepo[T]{
		inner:      base,
		foreignKey: b.parentFK,
		parentKey:  parentKey,
	}
}

func (b *boundResource[T]) Navigation(ctx context.Context, basePath string) wire.NavItem {
	label := humanizeSlug(b.slug)
	icon := "heroicon-o-rectangle-stack"
	group := ""
	sortOrder := 0
	var badge *wire.NavBadge

	if nr, ok := b.res.(NamedResource); ok {
		if l := nr.NavLabel(); l != "" {
			label = l
		}
		if ic := nr.NavIcon(); ic != "" {
			icon = ic
		}
		group = nr.NavGroup()
		sortOrder = nr.NavSort()
		badge = nr.NavBadge(ctx)
	}

	url := basePath + "/" + b.slug
	if b.cluster != "" {
		url = basePath + "/" + b.cluster + "/" + b.slug
	}

	return wire.NavItem{
		Label: label,
		URL:   url,
		Icon:  icon,
		Group: group,
		Sort:  sortOrder,
		Badge: badge,
	}
}

// actionDescriptors evaluates the resource action registry for a table target.
// Modal schemas are never serialized here; the client hydrates them lazily.
func (b *boundResource[T]) actionDescriptors(ctx context.Context, target action.ActionTarget, recordKey string) []wire.ActionDescriptor {
	ec := schema.NewEvalContext(ctx)
	ec.Operation = "table"
	ec.RecordKey = recordKey
	ec.TenantID = b.scopedTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.ID()
		ec.Locale = p.locale
	}
	if u, ok := CurrentUser(ctx); ok {
		ec.UserID = u.FilagoID()
	}

	var out []wire.ActionDescriptor
	for _, act := range b.actionRegistry.List() {
		if act.Target != target {
			continue
		}
		if desc, ok := act.Descriptor(ec); ok {
			out = append(out, desc)
		}
	}
	return out
}

func appendUniqueActions(dst []wire.ActionDescriptor, src ...wire.ActionDescriptor) []wire.ActionDescriptor {
	seen := make(map[string]struct{}, len(dst)+len(src))
	for _, d := range dst {
		seen[d.Name] = struct{}{}
	}
	for _, d := range src {
		if _, exists := seen[d.Name]; exists {
			continue
		}
		seen[d.Name] = struct{}{}
		dst = append(dst, d)
	}
	return dst
}

func (b *boundResource[T]) CanAccess(ctx context.Context, user PanelUser, ability string, recordKey string) bool {
	pol := b.policy()
	switch strings.ToLower(ability) {
	case "viewany":
		return pol.ViewAny(ctx, user)
	case "create":
		return pol.Create(ctx, user)
	case "reorder":
		return pol.Reorder(ctx, user)
	}

	rec, err := b.repository(ctx).Find(ctx, recordKey, b.scopedTenantID(ctx))
	if err != nil {
		return false
	}
	switch strings.ToLower(ability) {
	case "view":
		return pol.View(ctx, user, rec)
	case "update":
		return pol.Update(ctx, user, rec)
	case "delete":
		return pol.Delete(ctx, user, rec)
	case "restore":
		return pol.Restore(ctx, user, rec)
	case "forcedelete", "force_delete":
		return pol.ForceDelete(ctx, user, rec)
	default:
		return false
	}
}

func (b *boundResource[T]) GlobalSearch(ctx context.Context, query string, limit int) ([]wire.SearchResult, error) {
	if b.parentSlug != "" {
		// Nested resources are reachable only below a specific parent record;
		// returning a top-level URL would create broken search results.
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}
	searchCols := b.tableBP.SearchableColumns()
	pageRes, err := b.repository(ctx).Paginate(ctx, data.QuerySpec{
		TenantID:      b.scopedTenantID(ctx),
		Search:        query,
		SearchColumns: searchCols,
		Page:          1,
		PerPage:       limit,
	}, nil)
	if err != nil {
		return nil, err
	}

	panel, _ := CurrentPanel(ctx)
	baseURL := ""
	if panel != nil {
		baseURL = panel.resourceBaseURL(ctx, b)
	}

	user, hasUser := CurrentUser(ctx)
	results := make([]wire.SearchResult, 0, len(pageRes.Items))
	gsr, hasCustomGS := b.res.(GlobalSearchableResource[T])

	for _, item := range pageRes.Items {
		if hasUser && !b.policy().View(ctx, user, item) {
			continue
		}
		key := b.repository(ctx).KeyOf(item)
		title := key
		var details map[string]string
		if hasCustomGS {
			title = gsr.GlobalSearchTitle(item)
			details = gsr.GlobalSearchDetails(item)
		} else if len(searchCols) > 0 {
			if val, ok := data.ReadPath(item, searchCols[0]); ok && val != nil {
				title = fmt.Sprint(val)
			}
		}
		results = append(results, wire.SearchResult{
			Resource: b.slug,
			Title:    title,
			URL:      baseURL + "/" + key,
			Details:  details,
		})
	}
	return results, nil
}

// --- CRUD HTTP / Inertia Handlers ---

func (b *boundResource[T]) HandleIndex(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !b.policy().ViewAny(r.Context(), user) {
		return web.Abort(http.StatusForbidden)
	}

	panel, _ := CurrentPanel(r.Context())
	ctxTok := b.signContextToken(r, "table", "")

	params := parseTableQueryParams(r, table.RequestParams{
		TenantID:     b.scopedTenantID(r.Context()),
		ContextToken: ctxTok,
	})
	if b.tableBP.PersistSession() && r.HasSession() {
		params = table.MergeSessionPreferences(b.tableBP, table.NewRequestSessionStore(r), user.FilagoID(), params, len(r.URL.RawQuery) > 0)
	}

	tblPayload, err := table.Execute(r.Context(), b.tableBP, b.repository(r.Context()), params)
	if err != nil {
		return web.Fail(err)
	}

	// Surface the resource action registry on the table. Header/bulk actions are
	// request-evaluated (visibility/authorization), and row actions are hydrated
	// lazily on click via /_action/mount.
	resURL := ""
	if panel != nil {
		resURL = panel.resourceBaseURL(r.Context(), b)
	}
	tblPayload.HeaderActions = appendUniqueActions(tblPayload.HeaderActions, b.actionDescriptors(r.Context(), action.TargetHeader, "")...)
	tblPayload.BulkActions = appendUniqueActions(tblPayload.BulkActions, b.actionDescriptors(r.Context(), action.TargetBulk, "")...)
	for i := range tblPayload.Rows {
		row := &tblPayload.Rows[i]
		row.Actions = appendUniqueActions(row.Actions, b.actionDescriptors(r.Context(), action.TargetRow, row.Key)...)
		if b.CanAccess(r.Context(), user, "view", row.Key) {
			row.Actions = appendUniqueActions(row.Actions, wire.ActionDescriptor{
				Name:  "view",
				Label: "View",
				Icon:  "heroicon-m-eye",
				URL:   resURL + "/" + row.Key,
			})
		}
		if !b.modalMode && b.CanAccess(r.Context(), user, "update", row.Key) {
			row.Actions = appendUniqueActions(row.Actions, wire.ActionDescriptor{
				Name:  "edit",
				Label: "Edit",
				Icon:  "heroicon-m-pencil-square",
				URL:   resURL + "/" + row.Key + "/edit",
			})
		}
	}

	headerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.HeaderWidgets("index"), map[string]any{"tenant_id": params.TenantID})
	footerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.FooterWidgets("index"), map[string]any{"tenant_id": params.TenantID})

	return inertia.Render("Filago/ResourceIndex", inertia.Props{
		"resource":       b.slug,
		"title":          humanizeSlug(b.slug),
		"can_create":     b.policy().Create(r.Context(), user) && !b.modalMode,
		"create_url":     resURL + "/create",
		"modal_mode":     b.modalMode,
		"table":          tblPayload,
		"header_widgets": headerWidgets,
		"footer_widgets": footerWidgets,
	})
}

func (b *boundResource[T]) HandleCreate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !b.policy().Create(r.Context(), user) {
		return web.Abort(http.StatusForbidden)
	}

	ec := b.newEvalContext(r, "create", "", nil, nil)
	tok := b.signContextToken(r, "create", "")
	schemaPayload, err := schema.Evaluate(b.formBP, ec, tok, 1)
	if err != nil {
		return web.Fail(err)
	}

	panel, _ := CurrentPanel(r.Context())
	submitURL := ""
	if panel != nil {
		submitURL = panel.resourceBaseURL(r.Context(), b)
	}

	return inertia.Render("Filago/ResourceForm", inertia.Props{
		"resource":   b.slug,
		"operation":  "create",
		"title":      "Create " + humanizeSlug(b.slug),
		"submit_url": submitURL,
		"method":     "post",
		"csrf_token": csrfToken(r),
		"schema":     schemaPayload,
	})
}

func (b *boundResource[T]) HandleStore(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !b.policy().Create(r.Context(), user) {
		return web.Abort(http.StatusForbidden)
	}

	incoming, err := decodeStateBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	ec := b.newEvalContext(r, "create", "", nil, incoming)
	allowed, errs := schema.ValidateAndCollectDehydratable(b.formBP, ec)
	if len(errs) > 0 {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"errors":       errs,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	filtered := filterAllowedState(ec.State, allowed)
	panel, _ := CurrentPanel(r.Context())
	var stager schema.TempUploadStager
	if panel != nil {
		stager = panel.UploadStager()
	}
	if uploadErrs := schema.CommitUploads(r.Context(), b.formBP, stager, user.FilagoID(), filtered); len(uploadErrs) > 0 {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"errors":       uploadErrs,
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	var created T
	err = b.withTransaction(r.Context(), func(txCtx context.Context) error {
		var cerr error
		created, cerr = b.createFromState(txCtx, filtered)
		return cerr
	})
	if err != nil {
		return web.Fail(err)
	}

	key := b.repository(r.Context()).KeyOf(created)
	if panel != nil && panel.broadcaster != nil {
		panel.broadcaster.SendFlash(r, notify.Success("Created successfully").Build())
	}
	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.Created(map[string]any{
			"wire_version": wire.Version,
			"key":          key,
			"record":       created,
		})
	}
	dest := "/" + b.slug + "/" + key
	if panel != nil {
		dest = panel.resourceBaseURL(r.Context(), b) + "/" + key
	}
	return web.Redirect(dest)
}

func (b *boundResource[T]) HandleView(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	key := b.recordKeyFromRequest(r)

	rec, err := b.repository(r.Context()).Find(r.Context(), key, b.scopedTenantID(r.Context()))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if !b.policy().View(r.Context(), user, rec) {
		return web.Abort(http.StatusForbidden)
	}

	state, err := b.hydrateRecord(r.Context(), rec)
	if err != nil {
		return web.Fail(err)
	}

	bp := b.infolistBP
	if bp == nil {
		bp = b.formBP
	}
	ec := b.newEvalContext(r, "view", key, rec, state)
	tok := b.signContextToken(r, "view", key)
	infolistPayload, err := schema.Evaluate(bp, ec, tok, 1)
	if err != nil {
		return web.Fail(err)
	}

	relations := b.evaluateRelations(r, rec, key)
	headerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.HeaderWidgets("view"), map[string]any{"record_key": key})
	footerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.FooterWidgets("view"), map[string]any{"record_key": key})

	panel, _ := CurrentPanel(r.Context())
	panelURL := "/" + b.slug
	if panel != nil {
		panelURL = panel.resourceBaseURL(r.Context(), b)
	}

	return inertia.Render("Filago/ResourceView", inertia.Props{
		"resource":          b.slug,
		"record_key":        key,
		"title":             humanizeSlug(b.slug),
		"can_edit":          b.policy().Update(r.Context(), user, rec),
		"can_delete":        b.policy().Delete(r.Context(), user, rec),
		"edit_url":          panelURL + "/" + key + "/edit",
		"delete_url":        panelURL + "/" + key,
		"index_url":         panelURL,
		"infolist":          infolistPayload,
		"relation_managers": relations,
		"header_widgets":    headerWidgets,
		"footer_widgets":    footerWidgets,
	})
}

func (b *boundResource[T]) HandleEdit(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	key := b.recordKeyFromRequest(r)

	rec, err := b.repository(r.Context()).Find(r.Context(), key, b.scopedTenantID(r.Context()))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if !b.policy().Update(r.Context(), user, rec) {
		return web.Abort(http.StatusForbidden)
	}

	state, err := b.hydrateRecord(r.Context(), rec)
	if err != nil {
		return web.Fail(err)
	}

	ec := b.newEvalContext(r, "edit", key, rec, state)
	tok := b.signContextToken(r, "edit", key)
	schemaPayload, err := schema.Evaluate(b.formBP, ec, tok, 1)
	if err != nil {
		return web.Fail(err)
	}

	panel, _ := CurrentPanel(r.Context())
	submitURL := ""
	if panel != nil {
		submitURL = panel.resourceBaseURL(r.Context(), b)
		if !b.singular {
			submitURL += "/" + key
		}
	}

	return inertia.Render("Filago/ResourceForm", inertia.Props{
		"resource":          b.slug,
		"record_key":        key,
		"operation":         "edit",
		"title":             "Edit " + humanizeSlug(b.slug),
		"submit_url":        submitURL,
		"redirect_url":      submitURL,
		"method":            "put",
		"csrf_token":        csrfToken(r),
		"schema":            schemaPayload,
		"relation_managers": b.evaluateRelations(r, rec, key),
	})
}

func (b *boundResource[T]) HandleUpdate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	key := b.recordKeyFromRequest(r)

	rec, err := b.repository(r.Context()).Find(r.Context(), key, b.scopedTenantID(r.Context()))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if !b.policy().Update(r.Context(), user, rec) {
		return web.Abort(http.StatusForbidden)
	}

	incoming, err := decodeStateBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	ec := b.newEvalContext(r, "edit", key, rec, incoming)
	allowed, errs := schema.ValidateAndCollectDehydratable(b.formBP, ec)
	if len(errs) > 0 {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"errors":       errs,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	filtered := filterAllowedState(ec.State, allowed)
	panel, _ := CurrentPanel(r.Context())
	var stager schema.TempUploadStager
	if panel != nil {
		stager = panel.UploadStager()
	}
	if uploadErrs := schema.CommitUploads(r.Context(), b.formBP, stager, user.FilagoID(), filtered); len(uploadErrs) > 0 {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"errors":       uploadErrs,
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	var updated T
	err = b.withTransaction(r.Context(), func(txCtx context.Context) error {
		var uerr error
		updated, uerr = b.updateFromState(txCtx, key, filtered)
		return uerr
	})
	if err != nil {
		return web.Fail(err)
	}

	if panel != nil && panel.broadcaster != nil {
		panel.broadcaster.SendFlash(r, notify.Success("Saved changes").Build())
	}
	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.JSON(map[string]any{
			"wire_version": wire.Version,
			"key":          key,
			"record":       updated,
		})
	}
	dest := "/" + b.slug + "/" + key
	if panel != nil {
		dest = panel.resourceBaseURL(r.Context(), b)
		if !b.singular {
			dest += "/" + key
		}
	}
	return web.Redirect(dest)
}

func (b *boundResource[T]) HandleDelete(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	key := b.recordKeyFromRequest(r)

	rec, err := b.repository(r.Context()).Find(r.Context(), key, b.scopedTenantID(r.Context()))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if !b.policy().Delete(r.Context(), user, rec) {
		return web.Abort(http.StatusForbidden)
	}

	err = b.withTransaction(r.Context(), func(txCtx context.Context) error {
		return b.deleteRecord(txCtx, key, b.scopedTenantID(txCtx))
	})
	if err != nil {
		return web.Fail(err)
	}

	panel, _ := CurrentPanel(r.Context())
	if panel != nil && panel.broadcaster != nil {
		panel.broadcaster.SendFlash(r, notify.Success("Deleted successfully").Build())
	}
	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		return web.NoContent()
	}
	dest := "/" + b.slug
	if panel != nil {
		dest = panel.resourceBaseURL(r.Context(), b)
	}
	return web.Redirect(dest)
}

// --- Sub-Protocol Evaluators ---

func (b *boundResource[T]) ResolveSchema(ctx context.Context, op string, recordKey string) (*schema.Blueprint, map[string]any, error) {
	// Check if op refers to a mounted Action schema (e.g. "edit.createOption").
	if op != "create" && op != "edit" && op != "view" {
		parts := strings.Split(op, ".")
		frames := make([]wire.MountFrame, 0, len(parts))
		for _, p := range parts {
			frames = append(frames, wire.MountFrame{Action: p, RecordKey: recordKey})
		}
		if act, err := b.actionRegistry.Resolve(frames); err == nil && act.Schema != nil {
			return act.Schema, make(map[string]any), nil
		}
	}

	if op == "view" && b.infolistBP != nil {
		var state map[string]any
		if recordKey != "" {
			if rec, err := b.repository(ctx).Find(ctx, recordKey, b.scopedTenantID(ctx)); err == nil {
				state, _ = b.hydrateRecord(ctx, rec)
			}
		}
		return b.infolistBP, state, nil
	}

	state := make(map[string]any)
	if recordKey != "" {
		rec, err := b.repository(ctx).Find(ctx, recordKey, b.scopedTenantID(ctx))
		if err != nil {
			return nil, nil, err
		}
		state, err = b.hydrateRecord(ctx, rec)
		if err != nil {
			return nil, nil, err
		}
	}
	return b.formBP, state, nil
}

func (b *boundResource[T]) ResolveTable(ctx context.Context, relation string, parentKey string) (*table.Blueprint, error) {
	if relation == "" {
		return b.tableBP, nil
	}
	rm, ok := b.relations[relation]
	if !ok {
		return nil, fmt.Errorf("filago: unknown relation manager %q", relation)
	}
	return rm.ResolveTable(ctx, parentKey)
}

func (b *boundResource[T]) ResolveAction(_ context.Context, stack []wire.MountFrame) (*action.Action, error) {
	return b.actionRegistry.Resolve(stack)
}

func (b *boundResource[T]) MutateTableCell(ctx context.Context, user PanelUser, tenantID string, req wire.TableCellMutationRequest) table.CellMutationResult {
	if !b.res.IsScopedToTenant() {
		tenantID = ""
	}
	return table.MutateCell(ctx, b.tableBP, b.repository(ctx), tenantID, req, func(rec T) bool {
		return b.policy().Update(ctx, user, rec)
	})
}

func (b *boundResource[T]) ReorderTable(ctx context.Context, user PanelUser, tenantID string, orderedKeys []string) error {
	if !b.policy().Reorder(ctx, user) {
		return errors.New("filago: unauthorized reorder")
	}
	cfg := b.tableBP.ReorderConfig()
	if !cfg.Enabled || cfg.Column == "" {
		return errors.New("filago: table is not reorderable")
	}
	if !b.res.IsScopedToTenant() {
		tenantID = ""
	}
	return b.repository(ctx).Reorder(ctx, cfg.Column, orderedKeys, tenantID)
}

// --- Internal CRUD Helpers ---

func (b *boundResource[T]) hydrateRecord(ctx context.Context, rec T) (map[string]any, error) {
	state, err := b.accessor.Hydrate(rec)
	if err != nil {
		return nil, err
	}
	hooks := b.res.Hooks()
	if hooks.MutateFormDataBeforeFill != nil {
		state, err = hooks.MutateFormDataBeforeFill(ctx, rec, state)
		if err != nil {
			return nil, err
		}
	}
	return state, nil
}

func (b *boundResource[T]) createFromState(ctx context.Context, state map[string]any) (T, error) {
	var rec T
	hooks := b.res.Hooks()
	if hooks.MutateFormDataBeforeCreate != nil {
		var err error
		state, err = hooks.MutateFormDataBeforeCreate(ctx, state)
		if err != nil {
			return rec, err
		}
	}
	if err := b.accessor.Dehydrate(state, &rec, nil); err != nil {
		return rec, err
	}
	if tid := b.scopedTenantID(ctx); tid != "" {
		_ = data.WritePath(&rec, "tenant_id", tid)
	}
	if hooks.BeforeCreate != nil {
		if err := hooks.BeforeCreate(ctx, &rec); err != nil {
			return rec, err
		}
	}
	if err := b.repository(ctx).Create(ctx, &rec); err != nil {
		return rec, err
	}
	if hooks.AfterCreate != nil {
		if err := hooks.AfterCreate(ctx, rec); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

func (b *boundResource[T]) updateFromState(ctx context.Context, key string, state map[string]any) (T, error) {
	rec, err := b.repository(ctx).Find(ctx, key, b.scopedTenantID(ctx))
	if err != nil {
		return rec, err
	}
	hooks := b.res.Hooks()
	if hooks.MutateFormDataBeforeSave != nil {
		state, err = hooks.MutateFormDataBeforeSave(ctx, rec, state)
		if err != nil {
			return rec, err
		}
	}
	if err := b.accessor.Dehydrate(state, &rec, nil); err != nil {
		return rec, err
	}
	if hooks.BeforeSave != nil {
		if err := hooks.BeforeSave(ctx, &rec); err != nil {
			return rec, err
		}
	}
	if err := b.repository(ctx).Update(ctx, &rec); err != nil {
		return rec, err
	}
	if hooks.AfterSave != nil {
		if err := hooks.AfterSave(ctx, rec); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

func (b *boundResource[T]) deleteRecord(ctx context.Context, key string, tenantID string) error {
	rec, err := b.repository(ctx).Find(ctx, key, tenantID)
	if err != nil {
		return err
	}
	hooks := b.res.Hooks()
	if hooks.BeforeDelete != nil {
		if err := hooks.BeforeDelete(ctx, rec); err != nil {
			return err
		}
	}
	if err := b.repository(ctx).Delete(ctx, key, tenantID); err != nil {
		return err
	}
	if hooks.AfterDelete != nil {
		if err := hooks.AfterDelete(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func (b *boundResource[T]) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	panel, ok := CurrentPanel(ctx)
	if ok && panel.DatabaseTransactionsEnabled() && hasDatabase(ctx) {
		return db.Transaction(ctx, fn)
	}
	return fn(ctx)
}

func hasDatabase(ctx context.Context) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return db.From(ctx) != nil
}

func (b *boundResource[T]) recordKeyFromRequest(r *web.Request) string {
	if b.singular {
		if sr, ok := b.res.(SingularResource); ok {
			return sr.SingularRecordKey(r.Context())
		}
		return "singleton"
	}
	return r.PathValue("record")
}

func (b *boundResource[T]) newEvalContext(r *web.Request, op, recordKey string, record any, state map[string]any) *schema.EvalContext {
	ec := schema.NewEvalContext(r.Context())
	ec.Operation = op
	ec.RecordKey = recordKey
	ec.Record = record
	ec.State = schema.CloneState(state)
	ec.TenantID = b.scopedTenantID(r.Context())
	if p, ok := CurrentPanel(r.Context()); ok {
		ec.PanelID = p.id
		ec.Locale = p.locale
	}
	if u, ok := CurrentUser(r.Context()); ok {
		ec.UserID = u.FilagoID()
	}
	return ec
}

func (b *boundResource[T]) signContextToken(r *web.Request, op, recordKey string) string {
	p, ok := CurrentPanel(r.Context())
	if !ok || p.signer == nil {
		return ""
	}
	u, _ := CurrentUser(r.Context())
	uid := ""
	if u != nil {
		uid = u.FilagoID()
	}
	tok, _ := p.signer.Sign(security.ContextClaims{
		PanelID:   p.id,
		TenantID:  CurrentTenantID(r.Context()),
		UserID:    uid,
		SessionID: CurrentSessionID(r.Context()),
		Resource:  b.slug,
		RecordKey: recordKey,
		Operation: op,
	})
	return tok
}

type relationTabPayload struct {
	Key              string            `json:"key"`
	Title            string            `json:"title"`
	RelationshipType string            `json:"relationship_type"`
	Table            wire.TablePayload `json:"table"`
}

func (b *boundResource[T]) evaluateRelations(r *web.Request, parent T, parentKey string) []relationTabPayload {
	rms := b.res.RelationManagers()
	if len(rms) == 0 {
		return nil
	}
	out := make([]relationTabPayload, 0, len(rms))
	for _, rm := range rms {
		if rm == nil || !rm.CanViewForParent(r.Context(), parent) {
			continue
		}
		tbl, err := rm.ExecuteTable(r.Context(), parentKey, table.RequestParams{
			TenantID:     CurrentTenantID(r.Context()),
			ContextToken: b.signContextToken(r, "relation:"+rm.Key(), parentKey),
		})
		if err != nil {
			continue
		}
		out = append(out, relationTabPayload{
			Key:              rm.Key(),
			Title:            rm.Title(r.Context()),
			RelationshipType: rm.RelationshipType(),
			Table:            tbl,
		})
	}
	return out
}

// -----------------------------------------------------------------------------
// Typed RelationManager[Parent, Child] -> RegisteredRelationManager
// -----------------------------------------------------------------------------

// RelationManager[Parent, Child] manages HasMany, HasManyThrough, BelongsToMany,
// MorphMany, or MorphToMany sub-tables rendered as tabs on a parent Resource's View/Edit page.
type RelationManager[Parent, Child any] struct {
	RelationKey string
	Label       string
	Kind        string // "has_many" | "has_many_through" | "belongs_to_many" | "morph_many" | "morph_to_many"
	ForeignKey  string
	Repo        data.Repository[Child]
	BuildTable  func(b *table.Builder[Child]) *table.Blueprint
	CanView     func(ctx context.Context, parent Parent) bool
}

type boundRelationManager[Parent, Child any] struct {
	rm      RelationManager[Parent, Child]
	tableBP *table.Blueprint
}

// BindRelationManager wraps a typed RelationManager[Parent, Child] into a non-generic RegisteredRelationManager.
func BindRelationManager[Parent, Child any](rm RelationManager[Parent, Child]) RegisteredRelationManager {
	if rm.Kind == "" {
		rm.Kind = "has_many"
	}
	var bp *table.Blueprint
	if rm.BuildTable != nil {
		bp = rm.BuildTable(table.NewBuilder[Child]("rel_" + rm.RelationKey))
	} else {
		bp = table.NewBuilder[Child]("rel_" + rm.RelationKey).Build()
	}
	return &boundRelationManager[Parent, Child]{rm: rm, tableBP: bp}
}

func (b *boundRelationManager[Parent, Child]) Key() string              { return b.rm.RelationKey }
func (b *boundRelationManager[Parent, Child]) RelationshipType() string { return b.rm.Kind }
func (b *boundRelationManager[Parent, Child]) Title(_ context.Context) string {
	if b.rm.Label != "" {
		return b.rm.Label
	}
	return humanizeSlug(b.rm.RelationKey)
}

func (b *boundRelationManager[Parent, Child]) CanViewForParent(ctx context.Context, parent any) bool {
	if b.rm.CanView == nil {
		return true
	}
	if p, ok := parent.(Parent); ok {
		return b.rm.CanView(ctx, p)
	}
	if ptr, ok := parent.(*Parent); ok && ptr != nil {
		return b.rm.CanView(ctx, *ptr)
	}
	return false
}

func (b *boundRelationManager[Parent, Child]) ResolveTable(_ context.Context, _ string) (*table.Blueprint, error) {
	return b.tableBP, nil
}

func (b *boundRelationManager[Parent, Child]) ExecuteTable(ctx context.Context, parentKey string, params table.RequestParams) (wire.TablePayload, error) {
	if b.rm.ForeignKey != "" && parentKey != "" {
		if params.Filters == nil {
			params.Filters = make(map[string]any)
		}
		// Scope child query to parentKey via a dedicated filtered repository wrapper.
		scopedRepo := &parentScopedRepo[Child]{
			inner:      b.rm.Repo,
			foreignKey: b.rm.ForeignKey,
			parentKey:  parentKey,
		}
		return table.Execute(ctx, b.tableBP, scopedRepo, params)
	}
	return table.Execute(ctx, b.tableBP, b.rm.Repo, params)
}

type parentScopedRepo[T any] struct {
	inner      data.Repository[T]
	foreignKey string
	parentKey  string
}

func (r *parentScopedRepo[T]) KeyOf(rec T) string { return r.inner.KeyOf(rec) }
func (r *parentScopedRepo[T]) Find(ctx context.Context, key, tid string) (T, error) {
	rec, err := r.inner.Find(ctx, key, tid)
	if err != nil {
		return rec, err
	}
	if !r.belongsToParent(rec) {
		var zero T
		return zero, data.ErrNotFound
	}
	return rec, nil
}
func (r *parentScopedRepo[T]) Create(ctx context.Context, rec *T) error {
	if err := data.WritePath(rec, r.foreignKey, r.parentKey); err != nil {
		return err
	}
	return r.inner.Create(ctx, rec)
}
func (r *parentScopedRepo[T]) Update(ctx context.Context, rec *T) error {
	key := r.inner.KeyOf(*rec)
	current, err := r.inner.Find(ctx, key, "")
	if err != nil {
		return err
	}
	if !r.belongsToParent(current) {
		return data.ErrNotFound
	}
	return r.inner.Update(ctx, rec)
}
func (r *parentScopedRepo[T]) Delete(ctx context.Context, key, tid string) error {
	if _, err := r.Find(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.Delete(ctx, key, tid)
}
func (r *parentScopedRepo[T]) Restore(ctx context.Context, key, tid string) error {
	if _, err := r.Find(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.Restore(ctx, key, tid)
}
func (r *parentScopedRepo[T]) ForceDelete(ctx context.Context, key, tid string) error {
	if _, err := r.Find(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.ForceDelete(ctx, key, tid)
}
func (r *parentScopedRepo[T]) Reorder(ctx context.Context, col string, keys []string, tid string) error {
	for _, key := range keys {
		if _, err := r.Find(ctx, key, tid); err != nil {
			return err
		}
	}
	return r.inner.Reorder(ctx, col, keys, tid)
}
func (r *parentScopedRepo[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggs []data.AggregateRequest) (data.PageResult[T], error) {
	spec.Filters = append(spec.Filters, data.FilterClause{
		Key:      r.foreignKey,
		Operator: "eq",
		Value:    r.parentKey,
	})
	return r.inner.Paginate(ctx, spec, aggs)
}

func (r *parentScopedRepo[T]) belongsToParent(rec T) bool {
	val, ok := data.ReadPath(rec, r.foreignKey)
	if !ok || val == nil {
		return false
	}
	return fmt.Sprint(val) == r.parentKey
}

// --- Parsing & Utility Helpers ---

func decodeStateBody(r *web.Request) (map[string]any, error) {
	var body map[string]any
	if err := r.JSONInto(&body); err != nil {
		return nil, err
	}
	if nested, ok := body["state"].(map[string]any); ok {
		return nested, nil
	}
	if body == nil {
		return make(map[string]any), nil
	}
	return body, nil
}

func filterAllowedState(state map[string]any, allowed map[string]struct{}) map[string]any {
	out := make(map[string]any, len(allowed))
	for p := range allowed {
		ec := &schema.EvalContext{State: state}
		out[p] = ec.Get(p)
	}
	return out
}

func parseTableQueryParams(r *web.Request, base table.RequestParams) table.RequestParams {
	if r == nil || r.URL == nil {
		return base
	}
	q := r.URL.Query()
	if v := q.Get("tab"); v != "" {
		base.Tab = v
	}
	if v := q.Get("search"); v != "" {
		base.Search = v
	}
	if v := q.Get("sort"); v != "" {
		base.SortColumn = v
	}
	if v := q.Get("dir"); v != "" {
		base.SortDirection = v
	}
	if v := q.Get("group_by"); v != "" {
		base.GroupBy = v
	}
	if v := q.Get("cursor"); v != "" {
		base.Cursor = v
	}
	if v := q.Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			base.Page = n
		}
	}
	if v := q.Get("per_page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			base.PerPage = n
		}
	}
	if rawFilters := q.Get("filters"); rawFilters != "" {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(rawFilters), &parsed); err == nil {
			base.Filters = parsed
		}
	}
	return base
}

func humanizeSlug(slug string) string {
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' || r == '/' })
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func csrfToken(r *web.Request) string {
	if r == nil || !r.HasSession() {
		return ""
	}
	return r.Session().Token()
}
