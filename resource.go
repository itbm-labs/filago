package filago

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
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

// GloballySearchableAttributesResource overrides the columns searched by GlobalSearch
// (instead of defaulting to the table's searchable columns).
type GloballySearchableAttributesResource interface {
	GloballySearchableAttributes() []string
}

// GlobalSearchURLResource overrides the URL linked by a GlobalSearch result for T.
type GlobalSearchURLResource[T any] interface {
	GlobalSearchURL(record T, baseURL string) string
}

// GlobalSearchActionsResource attaches quick ActionDescriptors to each GlobalSearch hit.
type GlobalSearchActionsResource[T any] interface {
	GlobalSearchActions(ctx context.Context, record T) []wire.ActionDescriptor
}

// RecordTitleResource returns a human-readable title for a single record (used in breadcrumbs and headers).
type RecordTitleResource[T any] interface {
	RecordTitle(record T) string
}

// RecordSubNavigationResource customizes the record-level sub-navigation links shown on View/Edit pages.
type RecordSubNavigationResource[T any] interface {
	RecordSubNavigation(ctx context.Context, record T, baseURL string) []wire.NavItem
}

// ReplicableResource opts a Resource into the built-in ReplicateAction.
type ReplicableResource interface {
	Replicable() bool
}

// ReplicateMutator customizes a cloned record before ReplicateAction persists it.
type ReplicateMutator[T any] interface {
	MutateRecordBeforeReplicate(ctx context.Context, record *T) error
}

// FormSubActionsResource registers affix/embedded form sub-actions (such as Select
// CreateOptionAction / EditOptionAction) usable on standard Create & Edit pages as well as modals.
type FormSubActionsResource interface {
	FormSubActions() map[string]*action.Action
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

// AllowAllPolicy is the permissive ResourcePolicy[T] used when StrictAuthorization is disabled.
type AllowAllPolicy[T any] struct{}

func (AllowAllPolicy[T]) ViewAny(context.Context, PanelUser) bool        { return true }
func (AllowAllPolicy[T]) View(context.Context, PanelUser, T) bool        { return true }
func (AllowAllPolicy[T]) Create(context.Context, PanelUser) bool         { return true }
func (AllowAllPolicy[T]) Update(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Delete(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Restore(context.Context, PanelUser, T) bool     { return true }
func (AllowAllPolicy[T]) ForceDelete(context.Context, PanelUser, T) bool { return true }
func (AllowAllPolicy[T]) Reorder(context.Context, PanelUser) bool        { return true }

// DenyAllPolicy denies every operation unless explicitly permitted; used automatically
// for resources without a Policy() when Panel.StrictAuthorization(true) is enabled.
type DenyAllPolicy[T any] struct{}

func (DenyAllPolicy[T]) ViewAny(context.Context, PanelUser) bool        { return false }
func (DenyAllPolicy[T]) View(context.Context, PanelUser, T) bool        { return false }
func (DenyAllPolicy[T]) Create(context.Context, PanelUser) bool         { return false }
func (DenyAllPolicy[T]) Update(context.Context, PanelUser, T) bool      { return false }
func (DenyAllPolicy[T]) Delete(context.Context, PanelUser, T) bool      { return false }
func (DenyAllPolicy[T]) Restore(context.Context, PanelUser, T) bool     { return false }
func (DenyAllPolicy[T]) ForceDelete(context.Context, PanelUser, T) bool { return false }
func (DenyAllPolicy[T]) Reorder(context.Context, PanelUser) bool        { return false }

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
func (BaseResource[T]) Policy() ResourcePolicy[T]                     { return nil }

// boundResource is the type-erased immutable runtime adapter created by BindResource[T].
type boundResource[T any] struct {
	res        Resource[T]
	slug       string
	cluster    string
	parentSlug string
	parentFK   string
	singular   bool
	modalMode  bool
	replicable bool

	accessor       data.FieldAccessor[T]
	formBP         *schema.Blueprint
	infolistBP     *schema.Blueprint
	tableBP        *table.Blueprint
	actionRegistry *action.Registry
	formSubActions map[string]*action.Action
	relations      map[string]RegisteredRelationManager
	relationOrder  []RegisteredRelationManager
}

// BindResource compiles a generic Resource[T] into an immutable, race-free RegisteredResource.
func BindResource[T any](res Resource[T]) RegisteredResource {
	slug := strings.Trim(res.Slug(), "/")
	b := &boundResource[T]{
		res:            res,
		slug:           slug,
		accessor:       data.CompileAccessor[T](),
		actionRegistry: action.NewRegistry(),
		formSubActions: make(map[string]*action.Action),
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
	if rr, ok := res.(ReplicableResource); ok {
		b.replicable = rr.Replicable()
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
			b.relationOrder = append(b.relationOrder, rm)
		}
	}

	if fsr, ok := res.(FormSubActionsResource); ok {
		for k, sub := range fsr.FormSubActions() {
			if sub != nil {
				b.formSubActions[k] = sub
			}
		}
	}

	b.registerBuiltInActions()
	if ar, ok := res.(ActionableResource[T]); ok {
		b.actionRegistry.Add(ar.Actions()...)
	}

	return b
}

// resolveRecordForAction returns the typed record from ec.Record when already loaded
// (eliminating N+1 queries on Index), falling back to FindIncludingTrashed for direct
// /_action/mount and /_action/submit sub-protocol requests.
func (b *boundResource[T]) resolveRecordForAction(ec *schema.EvalContext) (T, bool, bool) {
	repo := b.repository(ec.Ctx)
	if rec, ok := schema.RecordAs[T](ec); ok {
		return rec, data.IsRecordTrashed(repo, rec), true
	}
	if ec.RecordKey == "" {
		var zero T
		return zero, false, false
	}
	rec, trashed, err := data.FindIncludingTrashed(ec.Ctx, repo, ec.RecordKey, b.scopedTenantID(ec.Ctx))
	if err != nil {
		var zero T
		return zero, false, false
	}
	return rec, trashed, true
}

func (b *boundResource[T]) registerBuiltInActions() {
	b.actionRegistry.Add(
		action.DeleteAction().
			WithVisible(func(ec *schema.EvalContext) bool {
				_, trashed, ok := b.resolveRecordForAction(ec)
				return ok && !trashed
			}).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				rec, trashed, ok := b.resolveRecordForAction(ec)
				return ok && !trashed && b.policyFor(ec.Ctx).Delete(ec.Ctx, u, rec)
			}).
			WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				tid := b.scopedTenantID(ec.Ctx)
				if err := b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
					return b.deleteRecord(txCtx, ec.RecordKey, tid)
				}); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Record deleted").Build(),
				), nil
			}),
		action.RestoreAction().
			WithVisible(func(ec *schema.EvalContext) bool {
				_, trashed, ok := b.resolveRecordForAction(ec)
				return ok && trashed
			}).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				rec, trashed, ok := b.resolveRecordForAction(ec)
				return ok && trashed && b.policyFor(ec.Ctx).Restore(ec.Ctx, u, rec)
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
			WithVisible(func(ec *schema.EvalContext) bool {
				_, trashed, ok := b.resolveRecordForAction(ec)
				return ok && trashed
			}).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				rec, trashed, ok := b.resolveRecordForAction(ec)
				return ok && trashed && b.policyFor(ec.Ctx).ForceDelete(ec.Ctx, u, rec)
			}).
			WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				if err := b.repository(ec.Ctx).ForceDelete(ec.Ctx, ec.RecordKey, b.scopedTenantID(ec.Ctx)); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Record permanently deleted").Build(),
				), nil
			}),
		action.BulkDeleteAction(100, func(ec *schema.EvalContext, keys []string) error {
			u, ok := CurrentUser(ec.Ctx)
			if !ok {
				return action.ErrActionUnauthorized
			}
			tid := b.scopedTenantID(ec.Ctx)
			pol := b.policyFor(ec.Ctx)
			return b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
				for _, key := range keys {
					rec, err := b.repository(txCtx).Find(txCtx, key, tid)
					if err != nil {
						return data.ErrNotFound
					}
					if !pol.Delete(txCtx, u, rec) {
						return action.ErrActionUnauthorized
					}
					if err := b.deleteRecord(txCtx, key, tid); err != nil {
						return err
					}
				}
				return nil
			})
		}).WithAuthorize(func(ec *schema.EvalContext) bool {
			u, ok := CurrentUser(ec.Ctx)
			return ok && b.policyFor(ec.Ctx).ViewAny(ec.Ctx, u)
		}),
	)

	// Register BulkRestore & BulkForceDelete whenever the resource's repository supports soft deletes.
	if _, supportsTrash := b.res.Repository().(data.TrashedFinder[T]); supportsTrash {
		b.actionRegistry.Add(
			action.BulkRestoreAction(100, func(ec *schema.EvalContext, keys []string) error {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return action.ErrActionUnauthorized
				}
				tid := b.scopedTenantID(ec.Ctx)
				pol := b.policyFor(ec.Ctx)
				return b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
					for _, key := range keys {
						rec, trashed, err := data.FindIncludingTrashed(txCtx, b.repository(txCtx), key, tid)
						if err != nil || !trashed {
							continue
						}
						if !pol.Restore(txCtx, u, rec) {
							return action.ErrActionUnauthorized
						}
						if err := b.repository(txCtx).Restore(txCtx, key, tid); err != nil {
							return err
						}
					}
					return nil
				})
			}).WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				return ok && b.policyFor(ec.Ctx).ViewAny(ec.Ctx, u)
			}),
			action.BulkForceDeleteAction(100, func(ec *schema.EvalContext, keys []string) error {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return action.ErrActionUnauthorized
				}
				tid := b.scopedTenantID(ec.Ctx)
				pol := b.policyFor(ec.Ctx)
				return b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
					for _, key := range keys {
						rec, _, err := data.FindIncludingTrashed(txCtx, b.repository(txCtx), key, tid)
						if err != nil {
							return data.ErrNotFound
						}
						if !pol.ForceDelete(txCtx, u, rec) {
							return action.ErrActionUnauthorized
						}
						if err := b.repository(txCtx).ForceDelete(txCtx, key, tid); err != nil {
							return err
						}
					}
					return nil
				})
			}).WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				return ok && b.policyFor(ec.Ctx).ViewAny(ec.Ctx, u)
			}),
		)
	}

	if b.replicable {
		b.actionRegistry.Add(
			action.ReplicateAction().
				AsRow().
				RequiresConfirmation("Replicate record", "Create a duplicate of this record?").
				WithVisible(func(ec *schema.EvalContext) bool {
					_, trashed, ok := b.resolveRecordForAction(ec)
					return ok && !trashed
				}).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					u, ok := CurrentUser(ec.Ctx)
					pol := b.policyFor(ec.Ctx)
					if !ok || !pol.Create(ec.Ctx, u) {
						return false
					}
					rec, trashed, ok := b.resolveRecordForAction(ec)
					return ok && !trashed && pol.View(ec.Ctx, u, rec)
				}).
				WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					rec, trashed, ok := b.resolveRecordForAction(ec)
					if !ok || trashed {
						return action.Halt(), data.ErrNotFound
					}
					clone := rec
					zeroRecordPrimaryKey(&clone)
					if err := b.withTransaction(ec.Ctx, func(txCtx context.Context) error {
						if mut, ok := b.res.(ReplicateMutator[T]); ok {
							if err := mut.MutateRecordBeforeReplicate(txCtx, &clone); err != nil {
								return err
							}
						}
						if tid := b.scopedTenantID(txCtx); tid != "" {
							_ = data.WritePath(&clone, "tenant_id", tid)
						}
						return b.repository(txCtx).Create(txCtx, &clone)
					}); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("table").WithNotification(
						notify.Success("Record replicated").Build(),
					), nil
				}),
		)
	}

	// In Simple (Modal) Resources mode, register Create, View (Infolist), & Edit modal actions over the Index table.
	if b.modalMode {
		viewBP := b.infolistBP
		if viewBP == nil {
			viewBP = b.formBP
		}
		createAct := action.CreateAction().
			WithSchema(b.formBP).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				return ok && b.policyFor(ec.Ctx).Create(ec.Ctx, u)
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
			})
		editAct := action.EditAction().
			WithSchema(b.formBP).
			WithVisible(func(ec *schema.EvalContext) bool {
				_, trashed, ok := b.resolveRecordForAction(ec)
				return ok && !trashed
			}).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				rec, trashed, ok := b.resolveRecordForAction(ec)
				return ok && !trashed && b.policyFor(ec.Ctx).Update(ec.Ctx, u, rec)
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
			})
		viewAct := action.ViewAction().
			WithSchema(viewBP).
			WithModal(wire.ModalConfig{
				Heading:      "View " + humanizeSlug(b.slug),
				Width:        "lg",
				SubmitLabel:  "Close",
				CancelLabel:  "Close",
				CloseByClick: true,
				A11yRole:     "dialog",
			}).
			WithVisible(func(ec *schema.EvalContext) bool {
				_, _, ok := b.resolveRecordForAction(ec)
				return ok
			}).
			WithAuthorize(func(ec *schema.EvalContext) bool {
				u, ok := CurrentUser(ec.Ctx)
				if !ok {
					return false
				}
				rec, _, ok := b.resolveRecordForAction(ec)
				return ok && b.policyFor(ec.Ctx).View(ec.Ctx, u, rec)
			}).
			WithFillForm(func(ec *schema.EvalContext) (map[string]any, error) {
				rec, _, err := data.FindIncludingTrashed(ec.Ctx, b.repository(ec.Ctx), ec.RecordKey, b.scopedTenantID(ec.Ctx))
				if err != nil {
					return nil, err
				}
				return b.hydrateRecord(ec.Ctx, rec)
			}).
			WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				return action.Close(), nil
			})

		for k, sub := range b.formSubActions {
			createAct.SubActions[k] = sub
			editAct.SubActions[k] = sub
		}

		b.actionRegistry.Add(createAct, viewAct, editAct)
	}
}

func zeroRecordPrimaryKey[T any](rec *T) {
	if rec == nil {
		return
	}
	v := reflect.ValueOf(rec).Elem()
	if v.Kind() != reflect.Struct {
		return
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		if strings.EqualFold(sf.Name, "ID") ||
			strings.Split(sf.Tag.Get("db"), ",")[0] == "id" ||
			strings.Split(sf.Tag.Get("json"), ",")[0] == "id" {
			f := v.Field(i)
			if f.CanSet() {
				f.Set(reflect.Zero(f.Type()))
			}
			return
		}
	}
}

func (b *boundResource[T]) Slug() string       { return b.slug }
func (b *boundResource[T]) Cluster() string    { return b.cluster }
func (b *boundResource[T]) ParentSlug() string { return b.parentSlug }
func (b *boundResource[T]) IsSingular() bool   { return b.singular }

func (b *boundResource[T]) RelationManagerByKey(key string) (RegisteredRelationManager, bool) {
	rm, ok := b.relations[key]
	return rm, ok
}

func (b *boundResource[T]) LoadRecord(ctx context.Context, recordKey string) (any, error) {
	if recordKey == "" {
		return nil, data.ErrNotFound
	}
	rec, _, err := data.FindIncludingTrashed(ctx, b.repository(ctx), recordKey, b.scopedTenantID(ctx))
	if err != nil {
		return nil, err
	}
	return rec, nil
}

func (b *boundResource[T]) HydrateRecordState(ctx context.Context, record any) (map[string]any, error) {
	if rec, ok := record.(T); ok {
		return b.hydrateRecord(ctx, rec)
	}
	if ptr, ok := record.(*T); ok && ptr != nil {
		return b.hydrateRecord(ctx, *ptr)
	}
	return nil, nil
}

func (b *boundResource[T]) RecordTitleByKey(ctx context.Context, recordKey string) string {
	if recordKey == "" {
		return ""
	}
	rtr, hasTitle := b.res.(RecordTitleResource[T])
	gsr, hasGS := b.res.(GlobalSearchableResource[T])
	if !hasTitle && !hasGS {
		return ""
	}
	rec, _, err := data.FindIncludingTrashed(ctx, b.repository(ctx), recordKey, b.scopedTenantID(ctx))
	if err != nil {
		return ""
	}
	if hasTitle {
		return rtr.RecordTitle(rec)
	}
	return gsr.GlobalSearchTitle(rec)
}

func (b *boundResource[T]) RecordSubNavigationByKey(ctx context.Context, recordKey string, baseURL string) ([]wire.NavItem, bool) {
	rsn, ok := b.res.(RecordSubNavigationResource[T])
	if !ok {
		return nil, false
	}
	rec, _, err := data.FindIncludingTrashed(ctx, b.repository(ctx), recordKey, b.scopedTenantID(ctx))
	if err != nil {
		return nil, false
	}
	return rsn.RecordSubNavigation(ctx, rec, baseURL), true
}

func (b *boundResource[T]) ResolveBulkKeys(ctx context.Context, tenantID string, query *wire.TableQueryState) ([]string, error) {
	if !b.res.IsScopedToTenant() {
		tenantID = ""
	}
	params := queryStateToRequestParams(tenantID, query)
	spec, _, _, _ := b.tableBP.BuildQuerySpec(params)
	keys, err := data.CollectMatchingKeys(ctx, b.repository(ctx), spec, 0)
	if err != nil {
		return nil, err
	}
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, action.ErrActionUnauthorized
	}
	return b.FilterAuthorizedBulkKeys(ctx, user, tenantID, keys)
}

func (b *boundResource[T]) FilterAuthorizedBulkKeys(ctx context.Context, user PanelUser, tenantID string, keys []string) ([]string, error) {
	if !b.res.IsScopedToTenant() {
		tenantID = ""
	}
	pol := b.policyFor(ctx)
	repo := b.repository(ctx)
	allowed := make([]string, 0, len(keys))
	for _, key := range keys {
		rec, _, err := data.FindIncludingTrashed(ctx, repo, key, tenantID)
		if err != nil {
			continue
		}
		if !pol.View(ctx, user, rec) {
			return nil, action.ErrActionUnauthorized
		}
		allowed = append(allowed, key)
	}
	return allowed, nil
}

func (b *boundResource[T]) LoadRelationshipOptions(ctx context.Context, user PanelUser, titleAttr, search string, limit int) ([]wire.SelectOption, error) {
	pol := b.policyFor(ctx)
	if !pol.ViewAny(ctx, user) {
		return []wire.SelectOption{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	if titleAttr == "" {
		titleAttr = "name"
	}
	repo := b.repository(ctx)
	spec := data.QuerySpec{
		TenantID: b.scopedTenantID(ctx),
		Search:   search,
		Page:     1,
		PerPage:  limit,
	}
	if search != "" {
		spec.SearchColumns = []string{titleAttr}
	}
	res, err := repo.Paginate(ctx, spec, nil)
	if err != nil {
		return nil, err
	}
	opts := make([]wire.SelectOption, 0, len(res.Items))
	for _, rec := range res.Items {
		if !pol.View(ctx, user, rec) {
			continue
		}
		key := repo.KeyOf(rec)
		label := key
		if val, ok := data.ReadPath(rec, titleAttr); ok && val != nil && fmt.Sprint(val) != "" {
			label = fmt.Sprint(val)
		}
		opts = append(opts, wire.SelectOption{Value: key, Label: label})
	}
	return opts, nil
}

func (b *boundResource[T]) policyFor(ctx context.Context) ResourcePolicy[T] {
	if p := b.res.Policy(); p != nil {
		return p
	}
	if ctx != nil {
		if panel, ok := CurrentPanel(ctx); ok && panel.StrictAuthorizationEnabled() {
			return DenyAllPolicy[T]{}
		}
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
		tenantID:   b.scopedTenantID(ctx),
	}
}

func (b *boundResource[T]) Navigation(ctx context.Context, basePath string) wire.NavItem {
	label := humanizeSlug(b.slug)
	icon := "heroicon-o-rectangle-stack"
	group := ""
	sortOrder := 0
	var badge *wire.NavBadge

	if r, ok := b.res.(interface{ NavLabel() string }); ok {
		if l := r.NavLabel(); l != "" {
			label = l
		}
	}
	if r, ok := b.res.(interface{ NavIcon() string }); ok {
		if ic := r.NavIcon(); ic != "" {
			icon = ic
		}
	}
	if r, ok := b.res.(interface{ NavGroup() string }); ok {
		group = r.NavGroup()
	}
	if r, ok := b.res.(interface{ NavSort() int }); ok {
		sortOrder = r.NavSort()
	}
	if r, ok := b.res.(interface {
		NavBadge(context.Context) *wire.NavBadge
	}); ok {
		badge = r.NavBadge(ctx)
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
	return b.actionDescriptorsForRecord(ctx, target, recordKey, nil)
}

// actionDescriptorsForRecord evaluates the action registry for target with an already-loaded
// record attached to ec.Record so row-level policies avoid N+1 repo.Find queries.
func (b *boundResource[T]) actionDescriptorsForRecord(ctx context.Context, target action.ActionTarget, recordKey string, record any) []wire.ActionDescriptor {
	ec := schema.NewEvalContext(ctx)
	ec.Operation = "table"
	ec.RecordKey = recordKey
	ec.Record = record
	ec.TenantID = b.scopedTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.ID()
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
	}
	if u, ok := CurrentUser(ctx); ok {
		ec.UserID = u.FilagoID()
	}

	isTrashed := false
	if target == action.TargetRow && record != nil {
		if typedRec, ok := record.(T); ok {
			isTrashed = data.IsRecordTrashed(b.repository(ctx), typedRec)
		}
	}
	var out []wire.ActionDescriptor
	for _, act := range b.actionRegistry.List() {
		if act.Target != target {
			continue
		}
		if isTrashed && act.Visible == nil {
			continue
		}
		if !b.modalMode && (act.Name == "create" || act.Name == "edit") && !act.OpensModal() && act.Run == nil && act.URL == nil {
			continue
		}
		if desc, ok := act.Descriptor(ec); ok {
			out = append(out, desc)
		}
	}
	return out
}

// pageHeaderActions evaluates actions eligible to appear in the page header of Create, View, or Edit pages.
func (b *boundResource[T]) pageHeaderActions(ctx context.Context, op string, recordKey string, record any) []wire.ActionDescriptor {
	ec := schema.NewEvalContext(ctx)
	ec.Operation = op
	ec.RecordKey = recordKey
	ec.Record = record
	ec.TenantID = b.scopedTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.ID()
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
	}
	if u, ok := CurrentUser(ctx); ok {
		ec.UserID = u.FilagoID()
	}

	var out []wire.ActionDescriptor
	for _, act := range b.actionRegistry.List() {
		if act.Target == action.TargetBulk || act.Target == action.ActionTarget("form") {
			continue
		}
		if op == "create" && act.Target != action.TargetHeader {
			continue
		}
		if act.Name == "create" || (op == "view" && act.Name == "view") || (op == "edit" && act.Name == "edit") {
			continue
		}
		if !b.modalMode && (act.Name == "create" || act.Name == "edit") && !act.OpensModal() && act.Run == nil && act.URL == nil {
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
	var mark func(list []wire.ActionDescriptor)
	mark = func(list []wire.ActionDescriptor) {
		for _, d := range list {
			if d.Name != "" {
				seen[d.Name] = struct{}{}
			}
			if len(d.Group) > 0 {
				mark(d.Group)
			}
		}
	}
	mark(dst)
	for _, d := range src {
		if _, exists := seen[d.Name]; exists {
			continue
		}
		mark([]wire.ActionDescriptor{d})
		dst = append(dst, d)
	}
	return dst
}

func (b *boundResource[T]) CanAccess(ctx context.Context, user PanelUser, ability string, recordKey string) bool {
	pol := b.policyFor(ctx)
	lower := strings.ToLower(ability)
	switch lower {
	case "viewany":
		return pol.ViewAny(ctx, user)
	case "create":
		return pol.Create(ctx, user)
	case "reorder":
		return pol.Reorder(ctx, user)
	}

	repo := b.repository(ctx)
	tid := b.scopedTenantID(ctx)
	var (
		rec T
		err error
	)
	if lower == "restore" || lower == "forcedelete" || lower == "force_delete" {
		rec, _, err = data.FindIncludingTrashed(ctx, repo, recordKey, tid)
	} else {
		rec, err = repo.Find(ctx, recordKey, tid)
	}
	if err != nil {
		return false
	}
	switch lower {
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
	var searchCols []string
	if attrRes, ok := b.res.(GloballySearchableAttributesResource); ok {
		searchCols = attrRes.GloballySearchableAttributes()
	}
	if len(searchCols) == 0 {
		searchCols = b.tableBP.SearchableColumns()
	}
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
	pol := b.policyFor(ctx)
	results := make([]wire.SearchResult, 0, len(pageRes.Items))
	gsr, hasCustomGS := b.res.(GlobalSearchableResource[T])
	gsURL, hasCustomURL := b.res.(GlobalSearchURLResource[T])
	gsActs, hasCustomActs := b.res.(GlobalSearchActionsResource[T])
	rtr, hasTitle := b.res.(RecordTitleResource[T])

	for _, item := range pageRes.Items {
		if hasUser && !pol.View(ctx, user, item) {
			continue
		}
		key := b.repository(ctx).KeyOf(item)
		title := key
		var details map[string]string
		if hasCustomGS {
			title = gsr.GlobalSearchTitle(item)
			details = gsr.GlobalSearchDetails(item)
		} else if hasTitle {
			title = rtr.RecordTitle(item)
		} else if len(searchCols) > 0 {
			if val, ok := data.ReadPath(item, searchCols[0]); ok && val != nil {
				title = fmt.Sprint(val)
			}
		}
		resultURL := baseURL + "/" + key
		if hasCustomURL {
			if custom := strings.TrimSpace(gsURL.GlobalSearchURL(item, baseURL)); custom != "" {
				resultURL = custom
			}
		}
		var actions []wire.ActionDescriptor
		if hasCustomActs {
			actions = gsActs.GlobalSearchActions(ctx, item)
		}
		results = append(results, wire.SearchResult{
			Resource: b.slug,
			Title:    title,
			URL:      resultURL,
			Details:  details,
			Actions:  actions,
		})
	}
	return results, nil
}

// --- CRUD HTTP / Inertia Handlers ---

func (b *boundResource[T]) attachIndexActions(ctx context.Context, user PanelUser, resURL string, tblPayload *wire.TablePayload, records []T) {
	pol := b.policyFor(ctx)
	tblPayload.HeaderActions = appendUniqueActions(tblPayload.HeaderActions, b.actionDescriptors(ctx, action.TargetHeader, "")...)
	tblPayload.BulkActions = appendUniqueActions(tblPayload.BulkActions, b.actionDescriptors(ctx, action.TargetBulk, "")...)
	for i := range tblPayload.Rows {
		row := &tblPayload.Rows[i]
		var rec T
		hasRec := i < len(records)
		if hasRec {
			rec = records[i]
			row.Actions = appendUniqueActions(row.Actions, b.actionDescriptorsForRecord(ctx, action.TargetRow, row.Key, rec)...)
		} else {
			row.Actions = appendUniqueActions(row.Actions, b.actionDescriptors(ctx, action.TargetRow, row.Key)...)
		}
		if !b.modalMode && hasRec && !row.Trashed {
			if pol.View(ctx, user, rec) {
				row.Actions = appendUniqueActions(row.Actions, wire.ActionDescriptor{
					Name:  "view",
					Label: "View",
					Icon:  "heroicon-m-eye",
					URL:   resURL + "/" + row.Key,
				})
			}
			if pol.Update(ctx, user, rec) {
				row.Actions = appendUniqueActions(row.Actions, wire.ActionDescriptor{
					Name:  "edit",
					Label: "Edit",
					Icon:  "heroicon-m-pencil-square",
					URL:   resURL + "/" + row.Key + "/edit",
				})
			}
		}
	}
}

func (b *boundResource[T]) HandleIndex(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	pol := b.policyFor(r.Context())
	if !pol.ViewAny(r.Context(), user) {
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

	resURL := ""
	if panel != nil {
		resURL = panel.resourceBaseURL(r.Context(), b)
	}

	loadTable := func(ctx context.Context) (wire.TablePayload, error) {
		tblPayload, records, err := table.ExecuteWithRecords(ctx, b.tableBP, b.repository(ctx), params)
		if err != nil {
			return wire.TablePayload{}, err
		}
		b.attachIndexActions(ctx, user, resURL, &tblPayload, records)
		return tblPayload, nil
	}

	headerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.HeaderWidgets("index"), map[string]any{"tenant_id": params.TenantID})
	footerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.FooterWidgets("index"), map[string]any{"tenant_id": params.TenantID})

	props := inertia.Props{
		"resource":       b.slug,
		"title":          humanizeSlug(b.slug),
		"can_create":     pol.Create(r.Context(), user) && !b.modalMode,
		"create_url":     resURL + "/create",
		"modal_mode":     b.modalMode,
		"header_widgets": headerWidgets,
		"footer_widgets": footerWidgets,
	}

	if b.tableBP.DeferLoading() {
		props["table"] = inertia.Defer(loadTable)
	} else {
		tblPayload, err := loadTable(r.Context())
		if err != nil {
			return web.Fail(err)
		}
		props["table"] = tblPayload
	}

	return inertia.Render("Filago/ResourceIndex", props)
}

func (b *boundResource[T]) HandleCreate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !b.policyFor(r.Context()).Create(r.Context(), user) {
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

	wFilters := map[string]any{"tenant_id": b.scopedTenantID(r.Context())}
	headerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.HeaderWidgets("create"), wFilters)
	footerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.FooterWidgets("create"), wFilters)

	return inertia.Render("Filago/ResourceForm", inertia.Props{
		"resource":       b.slug,
		"operation":      "create",
		"title":          "Create " + singularizeLabel(humanizeSlug(b.slug)),
		"submit_url":     submitURL,
		"cancel_url":     submitURL,
		"method":         "post",
		"csrf_token":     csrfToken(r),
		"schema":         schemaPayload,
		"header_actions": b.pageHeaderActions(r.Context(), "create", "", nil),
		"header_widgets": headerWidgets,
		"footer_widgets": footerWidgets,
	})
}

func singularizeLabel(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return "Record"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "ies") && len(trimmed) > 3 {
		return trimmed[:len(trimmed)-3] + "y"
	}
	for _, suf := range []string{"ses", "xes", "zes", "ches", "shes"} {
		if strings.HasSuffix(lower, suf) && len(trimmed) > len(suf) {
			return trimmed[:len(trimmed)-2]
		}
	}
	if strings.HasSuffix(lower, "s") && !strings.HasSuffix(lower, "ss") && !strings.HasSuffix(lower, "us") && !strings.HasSuffix(lower, "is") && len(trimmed) > 2 {
		return trimmed[:len(trimmed)-1]
	}
	return trimmed
}

func (b *boundResource[T]) HandleStore(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	if !b.policyFor(r.Context()).Create(r.Context(), user) {
		return web.Abort(http.StatusForbidden)
	}

	incoming, createAnother, err := decodeStateBodyWithMeta(r)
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
	committed, uploadErrs := schema.CommitUploadsWithExisting(r.Context(), b.formBP, stager, user.FilagoID(), filtered, nil)
	if len(uploadErrs) > 0 {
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
		schema.CleanupCommittedUploads(r.Context(), stager, committed)
		return web.Fail(err)
	}

	key := b.repository(r.Context()).KeyOf(created)
	if panel != nil && panel.broadcaster != nil {
		panel.broadcaster.SendFlash(r, notify.Success("Created successfully").Build())
	}

	baseURL := "/" + b.slug
	if panel != nil {
		baseURL = panel.resourceBaseURL(r.Context(), b)
	}
	dest := baseURL + "/" + key
	if createAnother {
		dest = baseURL + "/create"
	}

	if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
		respBody := map[string]any{
			"wire_version": wire.Version,
			"key":          key,
			"record":       created,
		}
		if createAnother {
			respBody["redirect_url"] = dest
		}
		return web.Created(respBody)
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
	pol := b.policyFor(r.Context())
	if !pol.View(r.Context(), user, rec) {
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

	editURL := panelURL + "/" + key + "/edit"
	deleteURL := panelURL + "/" + key
	canDelete := pol.Delete(r.Context(), user, rec)
	if b.singular {
		editURL = panelURL + "/edit"
		deleteURL = ""
		canDelete = false
	}

	title := humanizeSlug(b.slug)
	if rtr, ok := b.res.(RecordTitleResource[T]); ok {
		if t := rtr.RecordTitle(rec); t != "" {
			title = t
		}
	}

	return inertia.Render("Filago/ResourceView", inertia.Props{
		"resource":          b.slug,
		"record_key":        key,
		"title":             title,
		"can_edit":          pol.Update(r.Context(), user, rec),
		"can_delete":        canDelete,
		"edit_url":          editURL,
		"delete_url":        deleteURL,
		"index_url":         panelURL,
		"infolist":          infolistPayload,
		"header_actions":    b.pageHeaderActions(r.Context(), "view", key, rec),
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
	if !b.policyFor(r.Context()).Update(r.Context(), user, rec) {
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
	baseURL := ""
	submitURL := ""
	if panel != nil {
		baseURL = panel.resourceBaseURL(r.Context(), b)
		submitURL = baseURL
		if !b.singular {
			submitURL += "/" + key
		}
	}

	wFilters := map[string]any{"record_key": key, "tenant_id": b.scopedTenantID(r.Context())}
	headerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.HeaderWidgets("edit"), wFilters)
	footerWidgets, _ := widget.EvaluateAll(r.Context(), b.res.FooterWidgets("edit"), wFilters)

	return inertia.Render("Filago/ResourceForm", inertia.Props{
		"resource":          b.slug,
		"record_key":        key,
		"operation":         "edit",
		"title":             "Edit " + singularizeLabel(humanizeSlug(b.slug)),
		"submit_url":        submitURL,
		"cancel_url":        baseURL,
		"redirect_url":      submitURL,
		"method":            "put",
		"csrf_token":        csrfToken(r),
		"schema":            schemaPayload,
		"header_actions":    b.pageHeaderActions(r.Context(), "edit", key, rec),
		"relation_managers": b.evaluateRelations(r, rec, key),
		"header_widgets":    headerWidgets,
		"footer_widgets":    footerWidgets,
	})
}

func (b *boundResource[T]) HandleUpdate(r *web.Request) *web.Response {
	user, _ := CurrentUser(r.Context())
	key := b.recordKeyFromRequest(r)

	rec, err := b.repository(r.Context()).Find(r.Context(), key, b.scopedTenantID(r.Context()))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if !b.policyFor(r.Context()).Update(r.Context(), user, rec) {
		return web.Abort(http.StatusForbidden)
	}

	existingState, err := b.hydrateRecord(r.Context(), rec)
	if err != nil {
		return web.Fail(err)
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
	committed, uploadErrs := schema.CommitUploadsWithExisting(r.Context(), b.formBP, stager, user.FilagoID(), filtered, existingState)
	if len(uploadErrs) > 0 {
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
		schema.CleanupCommittedUploads(r.Context(), stager, committed)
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
	if !b.policyFor(r.Context()).Delete(r.Context(), user, rec) {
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
	bp, state, _, err := b.ResolveSchemaWithRecord(ctx, op, recordKey)
	return bp, state, err
}

func (b *boundResource[T]) ResolveSchemaWithRecord(ctx context.Context, op string, recordKey string) (*schema.Blueprint, map[string]any, any, error) {
	// Check if op refers to a mounted Action schema (e.g. "edit.createOption" or "refund").
	if op != "create" && op != "edit" && op != "view" {
		parts := strings.Split(op, ".")
		frames := make([]wire.MountFrame, 0, len(parts))
		for _, p := range parts {
			frames = append(frames, wire.MountFrame{Action: p, RecordKey: recordKey})
		}
		if act, err := b.ResolveAction(ctx, frames); err == nil && act.Schema != nil {
			var rec any
			if recordKey != "" {
				if loaded, _, err := data.FindIncludingTrashed(ctx, b.repository(ctx), recordKey, b.scopedTenantID(ctx)); err == nil {
					rec = loaded
				}
			}
			return act.Schema, make(map[string]any), rec, nil
		}
	}

	if op == "view" && b.infolistBP != nil {
		var state map[string]any
		var rec any
		if recordKey != "" {
			if loaded, err := b.repository(ctx).Find(ctx, recordKey, b.scopedTenantID(ctx)); err == nil {
				rec = loaded
				state, _ = b.hydrateRecord(ctx, loaded)
			}
		}
		return b.infolistBP, state, rec, nil
	}

	state := make(map[string]any)
	var rec any
	if recordKey != "" {
		loaded, err := b.repository(ctx).Find(ctx, recordKey, b.scopedTenantID(ctx))
		if err != nil {
			return nil, nil, nil, err
		}
		rec = loaded
		state, err = b.hydrateRecord(ctx, loaded)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return b.formBP, state, rec, nil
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
	if act, err := b.actionRegistry.Resolve(stack); err == nil {
		return act, nil
	}
	if len(stack) == 0 {
		return nil, action.ErrEmptyMountStack
	}

	// Support FormSubActions (e.g. CreateOptionAction / EditOptionAction / EmbeddedActions)
	// on standard Create & Edit pages even when SimpleModalMode is disabled.
	if len(stack) == 1 {
		frame := stack[0]
		if sub := b.lookupFormSubAction(frame); sub != nil {
			return sub, nil
		}
		if frame.ComponentPath != "" {
			if act, err := b.actionRegistry.Resolve([]wire.MountFrame{{Action: frame.ComponentPath + ":" + frame.Action, RecordKey: frame.RecordKey}}); err == nil {
				return act, nil
			}
		}
	}

	if len(stack) >= 2 && (stack[0].Action == "create" || stack[0].Action == "edit") {
		sub := b.lookupFormSubAction(stack[1])
		if sub == nil && stack[1].ComponentPath != "" {
			if a, err := b.actionRegistry.Resolve([]wire.MountFrame{{Action: stack[1].ComponentPath + ":" + stack[1].Action, RecordKey: stack[1].RecordKey}}); err == nil {
				sub = a
			}
		}
		if sub == nil {
			if a, err := b.actionRegistry.Resolve([]wire.MountFrame{stack[1]}); err == nil {
				sub = a
			}
		}
		if sub != nil {
			curr := sub
			for i := 2; i < len(stack); i++ {
				f := stack[i]
				var next *action.Action
				if f.ComponentPath != "" {
					next = curr.SubActions[f.ComponentPath+":"+f.Action]
				}
				if next == nil {
					next = curr.SubActions[f.Action]
				}
				if next == nil {
					return nil, fmt.Errorf("%w: %s", action.ErrActionNotFound, f.Action)
				}
				curr = next
			}
			return curr, nil
		}
	}

	return b.actionRegistry.Resolve(stack)
}

func (b *boundResource[T]) lookupFormSubAction(frame wire.MountFrame) *action.Action {
	if frame.ComponentPath != "" {
		if sub := b.formSubActions[frame.ComponentPath+":"+frame.Action]; sub != nil {
			return sub
		}
	}
	if sub := b.formSubActions[frame.Action]; sub != nil {
		return sub
	}
	if frame.ComponentPath == "" && frame.Action != "" {
		suffix := ":" + frame.Action
		for k, sub := range b.formSubActions {
			if strings.HasSuffix(k, suffix) {
				return sub
			}
		}
	}
	for _, parentName := range []string{"create", "edit"} {
		if pAct, err := b.actionRegistry.Resolve([]wire.MountFrame{{Action: parentName}}); err == nil {
			if frame.ComponentPath != "" {
				if sub := pAct.SubActions[frame.ComponentPath+":"+frame.Action]; sub != nil {
					return sub
				}
			}
			if sub := pAct.SubActions[frame.Action]; sub != nil {
				return sub
			}
			if frame.ComponentPath == "" && frame.Action != "" {
				suffix := ":" + frame.Action
				for k, sub := range pAct.SubActions {
					if strings.HasSuffix(k, suffix) {
						return sub
					}
				}
			}
		}
	}
	return nil
}

func (b *boundResource[T]) MutateTableCell(ctx context.Context, user PanelUser, tenantID string, req wire.TableCellMutationRequest) table.CellMutationResult {
	if !b.res.IsScopedToTenant() {
		tenantID = ""
	}
	return table.MutateCell(ctx, b.tableBP, b.repository(ctx), tenantID, req, func(rec T) bool {
		return b.policyFor(ctx).Update(ctx, user, rec)
	})
}

func (b *boundResource[T]) ReorderTable(ctx context.Context, user PanelUser, tenantID string, orderedKeys []string) error {
	if !b.policyFor(ctx).Reorder(ctx, user) {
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
	if tid := b.scopedTenantID(ctx); tid != "" {
		_ = data.WritePath(&rec, "tenant_id", tid)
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
		ec.UploadStager = p.uploadStager
		ec.Translate = p.translateFunc()
		ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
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
	tok, err := p.signer.Sign(security.ContextClaims{
		PanelID:   p.id,
		TenantID:  CurrentTenantID(r.Context()),
		UserID:    uid,
		SessionID: CurrentSessionID(r.Context()),
		Resource:  b.slug,
		RecordKey: recordKey,
		Operation: op,
	})
	if err != nil {
		return ""
	}
	return tok
}

type relationTabPayload struct {
	Key              string            `json:"key"`
	Title            string            `json:"title"`
	RelationshipType string            `json:"relationship_type"`
	Table            wire.TablePayload `json:"table"`
}

func (b *boundResource[T]) evaluateRelations(r *web.Request, parent T, parentKey string) []relationTabPayload {
	rms := b.relationOrder
	if len(rms) == 0 {
		rms = b.res.RelationManagers()
	}
	if len(rms) == 0 {
		return nil
	}
	user, _ := CurrentUser(r.Context())
	relCtx := withParentRecord(r.Context(), parent)
	relCtx = withParentCanUpdate(relCtx, b.policyFor(r.Context()).Update(r.Context(), user, parent))
	out := make([]relationTabPayload, 0, len(rms))
	for _, rm := range rms {
		if rm == nil || !rm.CanViewForParent(relCtx, parent) {
			continue
		}
		tbl, err := rm.ExecuteTable(relCtx, parentKey, table.RequestParams{
			TenantID:     CurrentTenantID(relCtx),
			ContextToken: b.signContextToken(r, "relation:"+rm.Key(), parentKey),
		})
		if err != nil {
			continue
		}
		out = append(out, relationTabPayload{
			Key:              rm.Key(),
			Title:            rm.Title(relCtx),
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
// MorphMany, or MorphToMany sub-tables rendered as tabs on a parent Resource's View/Edit page,
// including full modal CRUD, pivot/associate actions, inline cell editing, and reordering.
type RelationManager[Parent, Child any] struct {
	RelationKey             string
	Label                   string
	Kind                    string // "has_many" | "has_many_through" | "belongs_to_many" | "morph_many" | "morph_to_many"
	ForeignKey              string
	Repo                    data.Repository[Child]
	ForParent               func(parent Parent) data.Repository[Child]
	BuildTable              func(b *table.Builder[Child]) *table.Blueprint
	Form                    func(b *schema.Builder[Child]) *schema.Blueprint
	Infolist                func(b *schema.Builder[Child]) *schema.Blueprint
	PivotSchema             func(b *schema.Builder[map[string]any]) *schema.Blueprint
	Actions                 []*action.Action
	CanView                 func(ctx context.Context, parent Parent) bool
	CanCreate               func(ctx context.Context, parent Parent) bool
	CanEdit                 func(ctx context.Context, parent Parent, child Child) bool
	CanDelete               func(ctx context.Context, parent Parent, child Child) bool
	CanAttach               func(ctx context.Context, parent Parent) bool
	CanDetach               func(ctx context.Context, parent Parent, child Child) bool
	CanAssociate            func(ctx context.Context, parent Parent) bool
	CanDissociate           func(ctx context.Context, parent Parent, child Child) bool
	AttachFn                func(ctx context.Context, parent Parent, childKey string, pivot map[string]any) error
	DetachFn                func(ctx context.Context, parent Parent, childKey string) error
	AssociateFn             func(ctx context.Context, parent Parent, childKey string) error
	DissociateFn            func(ctx context.Context, parent Parent, childKey string) error
	SearchAttachableOptions func(ctx context.Context, parent Parent, search string) ([]wire.SelectOption, error)
}

type boundRelationManager[Parent, Child any] struct {
	rm             RelationManager[Parent, Child]
	accessor       data.FieldAccessor[Child]
	tableBP        *table.Blueprint
	formBP         *schema.Blueprint
	infolistBP     *schema.Blueprint
	pivotBP        *schema.Blueprint
	actionRegistry *action.Registry
}

// BindRelationManager wraps a typed RelationManager[Parent, Child] into a non-generic RegisteredRelationManager.
func BindRelationManager[Parent, Child any](rm RelationManager[Parent, Child]) RegisteredRelationManager {
	if rm.Kind == "" {
		rm.Kind = "has_many"
	}
	var tblBP *table.Blueprint
	if rm.BuildTable != nil {
		tblBP = rm.BuildTable(table.NewBuilder[Child]("rel_" + rm.RelationKey))
	} else {
		tblBP = table.NewBuilder[Child]("rel_" + rm.RelationKey).Build()
	}

	b := &boundRelationManager[Parent, Child]{
		rm:             rm,
		accessor:       data.CompileAccessor[Child](),
		tableBP:        tblBP,
		actionRegistry: action.NewRegistry(),
	}
	if rm.Form != nil {
		b.formBP = rm.Form(schema.NewBuilder[Child]())
	}
	if rm.Infolist != nil {
		b.infolistBP = rm.Infolist(schema.NewBuilder[Child]())
	}
	if rm.PivotSchema != nil {
		b.pivotBP = rm.PivotSchema(schema.NewBuilder[map[string]any]())
	}

	b.registerActions()
	if len(rm.Actions) > 0 {
		b.actionRegistry.Add(rm.Actions...)
	}
	return b
}

func (b *boundRelationManager[Parent, Child]) parentFromCtx(ctx context.Context) (Parent, bool) {
	var zero Parent
	raw, ok := CurrentParentRecord(ctx)
	if !ok {
		return zero, false
	}
	if p, ok := raw.(Parent); ok {
		return p, true
	}
	if ptr, ok := raw.(*Parent); ok && ptr != nil {
		return *ptr, true
	}
	return zero, false
}

func (b *boundRelationManager[Parent, Child]) scopedRepo(ctx context.Context, parentKey string) data.Repository[Child] {
	if parent, ok := b.parentFromCtx(ctx); ok {
		if b.rm.ForParent != nil {
			if scoped := b.rm.ForParent(parent); scoped != nil {
				return scoped
			}
		}
		if scoped, ok := invokeForParentMethod[Parent, Child](b.rm.Repo, parent); ok {
			return scoped
		}
	}
	if b.rm.ForeignKey != "" && parentKey != "" {
		return &parentScopedRepo[Child]{
			inner:      b.rm.Repo,
			foreignKey: b.rm.ForeignKey,
			parentKey:  parentKey,
			tenantID:   CurrentTenantID(ctx),
		}
	}
	return b.rm.Repo
}

func invokeForParentMethod[Parent, Child any](repo data.Repository[Child], parent Parent) (data.Repository[Child], bool) {
	if repo == nil {
		return nil, false
	}
	rv := reflect.ValueOf(repo)
	m := rv.MethodByName("ForParent")
	if !m.IsValid() || m.Type().NumIn() != 1 || m.Type().NumOut() != 1 {
		return nil, false
	}
	arg := reflect.ValueOf(parent)
	if !arg.IsValid() || !arg.Type().AssignableTo(m.Type().In(0)) {
		return nil, false
	}
	res := m.Call([]reflect.Value{arg})
	if len(res) != 1 || !res[0].IsValid() {
		return nil, false
	}
	if scoped, ok := res[0].Interface().(data.Repository[Child]); ok && scoped != nil {
		return scoped, true
	}
	return nil, false
}

func (b *boundRelationManager[Parent, Child]) parentKeyFromCtx(ctx context.Context) string {
	return CurrentParentKey(ctx)
}

func (b *boundRelationManager[Parent, Child]) resolveChildForAction(ec *schema.EvalContext) (Child, bool) {
	if rec, ok := schema.RecordAs[Child](ec); ok {
		return rec, true
	}
	if ec.RecordKey == "" {
		var zero Child
		return zero, false
	}
	repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
	if repo == nil {
		var zero Child
		return zero, false
	}
	rec, _, err := data.FindIncludingTrashed(ec.Ctx, repo, ec.RecordKey, ec.TenantID)
	if err != nil {
		var zero Child
		return zero, false
	}
	return rec, true
}

func (b *boundRelationManager[Parent, Child]) registerActions() {
	if b.formBP != nil {
		b.actionRegistry.Add(
			action.CreateAction().
				WithSchema(b.formBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					if b.rm.CanCreate == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanCreate(ec.Ctx, parent)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					var rec Child
					if err := b.accessor.Dehydrate(formData, &rec, nil); err != nil {
						return action.Halt(), err
					}
					if ec.TenantID != "" {
						_ = data.WritePath(&rec, "tenant_id", ec.TenantID)
					}
					repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
					if repo == nil {
						return action.Halt(), data.ErrNotFound
					}
					if err := repo.Create(ec.Ctx, &rec); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record created").Build(),
					), nil
				}),
			action.EditAction().
				WithSchema(b.formBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return false
					}
					if b.rm.CanEdit == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanEdit(ec.Ctx, parent, child)
				}).
				WithFillForm(func(ec *schema.EvalContext) (map[string]any, error) {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return nil, data.ErrNotFound
					}
					return b.accessor.Hydrate(child)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
					if repo == nil {
						return action.Halt(), data.ErrNotFound
					}
					rec, err := repo.Find(ec.Ctx, ec.RecordKey, ec.TenantID)
					if err != nil {
						return action.Halt(), err
					}
					if err := b.accessor.Dehydrate(formData, &rec, nil); err != nil {
						return action.Halt(), err
					}
					if ec.TenantID != "" {
						_ = data.WritePath(&rec, "tenant_id", ec.TenantID)
					}
					if err := repo.Update(ec.Ctx, &rec); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record saved").Build(),
					), nil
				}),
		)
	}

	if b.infolistBP != nil {
		b.actionRegistry.Add(
			action.ViewAction().
				WithSchema(b.infolistBP).
				WithModal(wire.ModalConfig{
					Heading:      "View " + b.Title(context.Background()),
					Width:        "lg",
					SubmitLabel:  "Close",
					CancelLabel:  "Close",
					CloseByClick: true,
					A11yRole:     "dialog",
				}).
				WithFillForm(func(ec *schema.EvalContext) (map[string]any, error) {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return nil, data.ErrNotFound
					}
					return b.accessor.Hydrate(child)
				}).
				WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					return action.Close(), nil
				}),
		)
	}

	if b.formBP != nil || b.rm.CanDelete != nil {
		b.actionRegistry.Add(
			action.DeleteAction().
				WithAuthorize(func(ec *schema.EvalContext) bool {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return false
					}
					if b.rm.CanDelete == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanDelete(ec.Ctx, parent, child)
				}).
				WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
					if repo == nil {
						return action.Halt(), data.ErrNotFound
					}
					if err := repo.Delete(ec.Ctx, ec.RecordKey, ec.TenantID); err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record deleted").Build(),
					), nil
				}),
		)
	}

	// Pivot (Attach / Detach) support — explicit closures or auto-detected data.PivotRepository[Parent, Child].
	pivotRepo, isPivotRepo := b.rm.Repo.(data.PivotRepository[Parent, Child])
	if b.rm.AttachFn != nil || isPivotRepo {
		recordSelect := b.buildAttachableSelectField("record_id", "Record")
		nodes := []schema.Node{recordSelect}
		if b.pivotBP != nil {
			nodes = append(nodes, b.pivotBP.Nodes()...)
		}
		attachBP := schema.NewBlueprint(nodes...)
		b.actionRegistry.Add(
			action.AttachAction().
				AsHeader().
				WithSchema(attachBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					if b.rm.CanAttach == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanAttach(ec.Ctx, parent)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					parent, ok := b.parentFromCtx(ec.Ctx)
					if !ok {
						return action.Halt(), data.ErrNotFound
					}
					childKey := strings.TrimSpace(fmt.Sprint(formData["record_id"]))
					if childKey == "" || childKey == "<nil>" {
						return action.Halt(), errors.New("record_id is required")
					}
					pivot := make(map[string]any)
					for k, v := range formData {
						if k != "record_id" {
							pivot[k] = v
						}
					}
					var err error
					if b.rm.AttachFn != nil {
						err = b.rm.AttachFn(ec.Ctx, parent, childKey, pivot)
					} else {
						err = pivotRepo.Attach(ec.Ctx, parent, childKey, pivot)
					}
					if err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record attached").Build(),
					), nil
				}),
		)
	}
	if b.rm.DetachFn != nil || isPivotRepo {
		b.actionRegistry.Add(
			action.DetachAction().
				AsRow().
				WithAuthorize(func(ec *schema.EvalContext) bool {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return false
					}
					if b.rm.CanDetach == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanDetach(ec.Ctx, parent, child)
				}).
				WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					parent, ok := b.parentFromCtx(ec.Ctx)
					if !ok {
						return action.Halt(), data.ErrNotFound
					}
					var err error
					if b.rm.DetachFn != nil {
						err = b.rm.DetachFn(ec.Ctx, parent, ec.RecordKey)
					} else {
						err = pivotRepo.Detach(ec.Ctx, parent, ec.RecordKey)
					}
					if err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record detached").Build(),
					), nil
				}),
			action.DetachBulkAction(200, func(ec *schema.EvalContext, keys []string) error {
				parent, ok := b.parentFromCtx(ec.Ctx)
				if !ok {
					return data.ErrNotFound
				}
				repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
				for _, k := range keys {
					if b.rm.CanDetach != nil && repo != nil {
						child, _, err := data.FindIncludingTrashed(ec.Ctx, repo, k, ec.TenantID)
						if err != nil || !b.rm.CanDetach(ec.Ctx, parent, child) {
							continue
						}
					}
					var err error
					if b.rm.DetachFn != nil {
						err = b.rm.DetachFn(ec.Ctx, parent, k)
					} else {
						err = pivotRepo.Detach(ec.Ctx, parent, k)
					}
					if err != nil {
						return err
					}
				}
				return nil
			}).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					if b.rm.CanDetach == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					_, ok := b.parentFromCtx(ec.Ctx)
					return ok
				}),
		)
	}

	// Associate / Dissociate support — explicit closures or auto-detected data.AssociateRepository[Parent, Child].
	assocRepo, isAssocRepo := b.rm.Repo.(data.AssociateRepository[Parent, Child])
	if b.rm.AssociateFn != nil || isAssocRepo {
		assocBP := schema.NewBlueprint(b.buildAttachableSelectField("record_id", "Record"))
		b.actionRegistry.Add(
			action.AssociateAction().
				AsHeader().
				WithSchema(assocBP).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					if b.rm.CanAssociate == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanAssociate(ec.Ctx, parent)
				}).
				WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
					parent, ok := b.parentFromCtx(ec.Ctx)
					if !ok {
						return action.Halt(), data.ErrNotFound
					}
					childKey := strings.TrimSpace(fmt.Sprint(formData["record_id"]))
					if childKey == "" || childKey == "<nil>" {
						return action.Halt(), errors.New("record_id is required")
					}
					var err error
					if b.rm.AssociateFn != nil {
						err = b.rm.AssociateFn(ec.Ctx, parent, childKey)
					} else {
						err = assocRepo.Associate(ec.Ctx, parent, childKey)
					}
					if err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record associated").Build(),
					), nil
				}),
		)
	}
	if b.rm.DissociateFn != nil || isAssocRepo {
		b.actionRegistry.Add(
			action.DissociateAction().
				AsRow().
				WithAuthorize(func(ec *schema.EvalContext) bool {
					child, ok := b.resolveChildForAction(ec)
					if !ok {
						return false
					}
					if b.rm.CanDissociate == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					parent, ok := b.parentFromCtx(ec.Ctx)
					return ok && b.rm.CanDissociate(ec.Ctx, parent, child)
				}).
				WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					parent, ok := b.parentFromCtx(ec.Ctx)
					if !ok {
						return action.Halt(), data.ErrNotFound
					}
					var err error
					if b.rm.DissociateFn != nil {
						err = b.rm.DissociateFn(ec.Ctx, parent, ec.RecordKey)
					} else {
						err = assocRepo.Dissociate(ec.Ctx, parent, ec.RecordKey)
					}
					if err != nil {
						return action.Halt(), err
					}
					return action.Close().WithReload("relation_managers").WithNotification(
						notify.Success("Record dissociated").Build(),
					), nil
				}),
			action.DissociateBulkAction(200, func(ec *schema.EvalContext, keys []string) error {
				parent, ok := b.parentFromCtx(ec.Ctx)
				if !ok {
					return data.ErrNotFound
				}
				repo := b.scopedRepo(ec.Ctx, b.parentKeyFromCtx(ec.Ctx))
				for _, k := range keys {
					if b.rm.CanDissociate != nil && repo != nil {
						child, _, err := data.FindIncludingTrashed(ec.Ctx, repo, k, ec.TenantID)
						if err != nil || !b.rm.CanDissociate(ec.Ctx, parent, child) {
							continue
						}
					}
					var err error
					if b.rm.DissociateFn != nil {
						err = b.rm.DissociateFn(ec.Ctx, parent, k)
					} else {
						err = assocRepo.Dissociate(ec.Ctx, parent, k)
					}
					if err != nil {
						return err
					}
				}
				return nil
			}).
				WithAuthorize(func(ec *schema.EvalContext) bool {
					if b.rm.CanDissociate == nil {
						return ParentCanUpdate(ec.Ctx)
					}
					_, ok := b.parentFromCtx(ec.Ctx)
					return ok
				}),
		)
	}
}

func (b *boundRelationManager[Parent, Child]) buildAttachableSelectField(path, label string) *schema.Field {
	field := schema.Select(path).Label(label).Required().Searchable()
	if b.rm.SearchAttachableOptions != nil {
		field.GetSearchResultsUsing(func(ec *schema.EvalContext, search string) ([]wire.SelectOption, error) {
			parent, _ := b.parentFromCtx(ec.Ctx)
			return b.rm.SearchAttachableOptions(ec.Ctx, parent, search)
		}).OptionsFn(func(ec *schema.EvalContext) []wire.SelectOption {
			parent, _ := b.parentFromCtx(ec.Ctx)
			opts, err := b.rm.SearchAttachableOptions(ec.Ctx, parent, "")
			if err != nil {
				return nil
			}
			return opts
		})
	}
	return field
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

func (b *boundRelationManager[Parent, Child]) relationActionDescriptors(ctx context.Context, target action.ActionTarget, recordKey string, record any) []wire.ActionDescriptor {
	ec := schema.NewEvalContext(ctx)
	ec.Operation = "relation:" + b.rm.RelationKey
	ec.RecordKey = recordKey
	ec.Record = record
	ec.TenantID = CurrentTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.ID()
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
		ec.Translate = p.translateFunc()
		ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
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

func (b *boundRelationManager[Parent, Child]) ExecuteTable(ctx context.Context, parentKey string, params table.RequestParams) (wire.TablePayload, error) {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	repo := b.scopedRepo(ctx, parentKey)
	tblPayload, records, err := table.ExecuteWithRecords(ctx, b.tableBP, repo, params)
	if err != nil {
		return wire.TablePayload{}, err
	}

	tblPayload.HeaderActions = appendUniqueActions(tblPayload.HeaderActions, b.relationActionDescriptors(ctx, action.TargetHeader, "", nil)...)
	tblPayload.BulkActions = appendUniqueActions(tblPayload.BulkActions, b.relationActionDescriptors(ctx, action.TargetBulk, "", nil)...)
	for i := range tblPayload.Rows {
		row := &tblPayload.Rows[i]
		var rec any
		if i < len(records) {
			rec = records[i]
		}
		row.Actions = appendUniqueActions(row.Actions, b.relationActionDescriptors(ctx, action.TargetRow, row.Key, rec)...)
	}
	return tblPayload, nil
}

func (b *boundRelationManager[Parent, Child]) ResolveAction(_ context.Context, _ string, stack []wire.MountFrame) (*action.Action, error) {
	return b.actionRegistry.Resolve(stack)
}

func (b *boundRelationManager[Parent, Child]) ResolveSchema(ctx context.Context, parentKey string, op string, recordKey string) (*schema.Blueprint, map[string]any, any, error) {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	parts := strings.Split(op, ".")
	frames := make([]wire.MountFrame, 0, len(parts))
	for _, part := range parts {
		frames = append(frames, wire.MountFrame{Action: part, RecordKey: recordKey})
	}
	act, err := b.actionRegistry.Resolve(frames)
	if err != nil || act.Schema == nil {
		return nil, nil, nil, action.ErrActionNotFound
	}
	state := make(map[string]any)
	var rec any
	if recordKey != "" {
		if repo := b.scopedRepo(ctx, parentKey); repo != nil {
			if loaded, _, err := data.FindIncludingTrashed(ctx, repo, recordKey, CurrentTenantID(ctx)); err == nil {
				rec = loaded
				state, _ = b.accessor.Hydrate(loaded)
			}
		}
	}
	return act.Schema, state, rec, nil
}

func (b *boundRelationManager[Parent, Child]) MutateTableCell(ctx context.Context, _ PanelUser, tenantID string, parentKey string, req wire.TableCellMutationRequest) table.CellMutationResult {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	repo := b.scopedRepo(ctx, parentKey)
	return table.MutateCell(ctx, b.tableBP, repo, tenantID, req, func(child Child) bool {
		if b.rm.CanEdit == nil {
			return ParentCanUpdate(ctx)
		}
		parent, ok := b.parentFromCtx(ctx)
		return ok && b.rm.CanEdit(ctx, parent, child)
	})
}

func (b *boundRelationManager[Parent, Child]) ReorderTable(ctx context.Context, _ PanelUser, tenantID string, parentKey string, orderedKeys []string) error {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	cfg := b.tableBP.ReorderConfig()
	if !cfg.Enabled || cfg.Column == "" {
		return errors.New("filago: relation table is not reorderable")
	}
	repo := b.scopedRepo(ctx, parentKey)
	if repo == nil {
		return data.ErrNotFound
	}
	if b.rm.CanEdit == nil {
		if !ParentCanUpdate(ctx) {
			return errors.New("filago: unauthorized reorder")
		}
	} else {
		parent, ok := b.parentFromCtx(ctx)
		if !ok {
			return errors.New("filago: unauthorized reorder")
		}
		if len(orderedKeys) == 0 && !ParentCanUpdate(ctx) {
			return errors.New("filago: unauthorized reorder")
		}
		for _, k := range orderedKeys {
			child, err := repo.Find(ctx, k, tenantID)
			if err != nil || !b.rm.CanEdit(ctx, parent, child) {
				return errors.New("filago: unauthorized reorder")
			}
		}
	}
	return repo.Reorder(ctx, cfg.Column, orderedKeys, tenantID)
}

func (b *boundRelationManager[Parent, Child]) ResolveBulkKeys(ctx context.Context, tenantID string, parentKey string, query *wire.TableQueryState) ([]string, error) {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	params := queryStateToRequestParams(tenantID, query)
	spec, _, _, _ := b.tableBP.BuildQuerySpec(params)
	return data.CollectMatchingKeys(ctx, b.scopedRepo(ctx, parentKey), spec, 0)
}

func (b *boundRelationManager[Parent, Child]) FilterAuthorizedBulkKeys(ctx context.Context, _ PanelUser, tenantID, parentKey string, keys []string) ([]string, error) {
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	repo := b.scopedRepo(ctx, parentKey)
	if repo == nil {
		return nil, data.ErrNotFound
	}
	seen := make(map[string]struct{}, len(keys))
	allowed := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		if _, _, err := data.FindIncludingTrashed(ctx, repo, k, tenantID); err != nil {
			continue
		}
		allowed = append(allowed, k)
	}
	return allowed, nil
}

func (b *boundRelationManager[Parent, Child]) HydrateRecordState(_ context.Context, record any) (map[string]any, error) {
	if rec, ok := record.(Child); ok {
		return b.accessor.Hydrate(rec)
	}
	if ptr, ok := record.(*Child); ok && ptr != nil {
		return b.accessor.Hydrate(*ptr)
	}
	return nil, data.ErrNotFound
}

func (b *boundRelationManager[Parent, Child]) LoadChild(ctx context.Context, parentKey string, childKey string) (any, error) {
	if childKey == "" {
		return nil, data.ErrNotFound
	}
	if parentKey != "" {
		ctx = context.WithValue(ctx, ctxKeyParentKey, parentKey)
	}
	repo := b.scopedRepo(ctx, parentKey)
	if repo == nil {
		return nil, data.ErrNotFound
	}
	rec, _, err := data.FindIncludingTrashed(ctx, repo, childKey, CurrentTenantID(ctx))
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// -----------------------------------------------------------------------------
// Parent-Scoped Repository Wrapper (with Tenant Isolation & Soft-Delete Support)
// -----------------------------------------------------------------------------

type parentScopedRepo[T any] struct {
	inner      data.Repository[T]
	foreignKey string
	parentKey  string
	tenantID   string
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

func (r *parentScopedRepo[T]) FindTrashed(ctx context.Context, key, tid string) (T, bool, error) {
	rec, trashed, err := data.FindIncludingTrashed(ctx, r.inner, key, tid)
	if err != nil {
		var zero T
		return zero, false, err
	}
	if !r.belongsToParent(rec) {
		var zero T
		return zero, false, data.ErrNotFound
	}
	return rec, trashed, nil
}

func (r *parentScopedRepo[T]) IsTrashed(rec T) bool {
	return data.IsRecordTrashed(r.inner, rec)
}

func (r *parentScopedRepo[T]) Create(ctx context.Context, rec *T) error {
	if err := data.WritePath(rec, r.foreignKey, r.parentKey); err != nil {
		return err
	}
	return r.inner.Create(ctx, rec)
}

func (r *parentScopedRepo[T]) Update(ctx context.Context, rec *T) error {
	key := r.inner.KeyOf(*rec)
	current, err := r.inner.Find(ctx, key, r.tenantID)
	if err != nil {
		return err
	}
	if !r.belongsToParent(current) {
		return data.ErrNotFound
	}
	if err := data.WritePath(rec, r.foreignKey, r.parentKey); err != nil {
		return err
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
	if _, _, err := r.FindTrashed(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.Restore(ctx, key, tid)
}

func (r *parentScopedRepo[T]) ForceDelete(ctx context.Context, key, tid string) error {
	if _, _, err := r.FindTrashed(ctx, key, tid); err != nil {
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
	state, _, err := decodeStateBodyWithMeta(r)
	return state, err
}

func decodeStateBodyWithMeta(r *web.Request) (map[string]any, bool, error) {
	var body map[string]any
	if err := r.JSONInto(&body); err != nil {
		return nil, false, err
	}
	createAnother, _ := body["create_another"].(bool)
	if nested, ok := body["state"].(map[string]any); ok {
		return nested, createAnother, nil
	}
	if body == nil {
		return make(map[string]any), createAnother, nil
	}
	if _, hasMeta := body["create_another"]; hasMeta {
		cp := make(map[string]any, len(body)-1)
		for k, v := range body {
			if k != "create_another" {
				cp[k] = v
			}
		}
		return cp, createAnother, nil
	}
	return body, createAnother, nil
}

func filterAllowedState(state map[string]any, allowed map[string]struct{}) map[string]any {
	out := make(map[string]any, len(allowed))
	for p := range allowed {
		ec := &schema.EvalContext{State: state}
		out[p] = ec.Get(p)
	}
	return out
}

func queryStateToRequestParams(tenantID string, q *wire.TableQueryState) table.RequestParams {
	params := table.RequestParams{TenantID: tenantID}
	if q == nil {
		return params
	}
	params.Tab = q.Tab
	params.Search = q.Search
	if q.Sort != nil {
		params.SortColumn = q.Sort.Column
		params.SortDirection = q.Sort.Direction
	}
	params.Filters = q.Filters
	params.GroupBy = q.GroupBy
	return params
}

func parseTableQueryParams(r *web.Request, base table.RequestParams) table.RequestParams {
	if r == nil || r.URL == nil {
		return base
	}
	q := r.URL.Query()
	if len(q) == 0 {
		return base
	}

	explicit := make(map[string]bool, len(q))
	for k, v := range base.ExplicitKeys {
		explicit[k] = v
	}
	for k := range q {
		explicit[k] = true
	}

	if q.Has("tab") {
		base.Tab = q.Get("tab")
	}
	if q.Has("search") {
		base.Search = q.Get("search")
	}
	if q.Has("sort") {
		base.SortColumn = q.Get("sort")
	}
	if q.Has("dir") {
		base.SortDirection = q.Get("dir")
	}
	if q.Has("group_by") {
		base.GroupBy = q.Get("group_by")
	}
	if q.Has("cursor") {
		base.Cursor = q.Get("cursor")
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
	if q.Has("filters") {
		rawFilters := strings.TrimSpace(q.Get("filters"))
		if rawFilters == "" || rawFilters == "{}" {
			base.Filters = make(map[string]any)
		} else {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(rawFilters), &parsed); err == nil {
				base.Filters = parsed
			}
		}
	}
	if q.Has("hidden_columns") || q.Has("hidden") {
		rawHidden := strings.TrimSpace(q.Get("hidden_columns"))
		if !q.Has("hidden_columns") {
			rawHidden = strings.TrimSpace(q.Get("hidden"))
		}
		base.HiddenColumns = parseHiddenColumnsParam(rawHidden)
	}
	if v := strings.TrimSpace(q.Get("reset_table")); v == "1" || strings.EqualFold(v, "true") {
		base.ResetSession = true
	}
	base.ExplicitKeys = explicit
	return base
}

func parseHiddenColumnsParam(raw string) map[string]bool {
	out := make(map[string]bool)
	if raw == "" || raw == "[]" || raw == "{}" {
		return out
	}
	if strings.HasPrefix(raw, "[") {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err == nil {
			for _, col := range list {
				if col = strings.TrimSpace(col); col != "" {
					out[col] = true
				}
			}
			return out
		}
	}
	if strings.HasPrefix(raw, "{") {
		var m map[string]bool
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			for col, hidden := range m {
				if col = strings.TrimSpace(col); col != "" {
					out[col] = hidden
				}
			}
			return out
		}
	}
	for _, part := range strings.Split(raw, ",") {
		if col := strings.TrimSpace(part); col != "" {
			out[col] = true
		}
	}
	return out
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
