package filago

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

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
	rm         RelationManager[Parent, Child]
	accessor   data.FieldAccessor[Child]
	tableBP    *table.Blueprint
	formBP     *schema.Blueprint
	infolistBP *schema.Blueprint
	pivotBP    *schema.Blueprint
	actions    *action.Registry
}

// BindRelationManager wraps a typed RelationManager[Parent, Child] into a non-generic RegisteredRelationManager.
func BindRelationManager[Parent, Child any](rm RelationManager[Parent, Child]) RegisteredRelationManager {
	if rm.Kind == "" {
		rm.Kind = "has_many"
		if kind := repositoryKind(rm.Repo); kind != "" {
			rm.Kind = kind
		}
	}
	b := &boundRelationManager[Parent, Child]{
		rm:       rm,
		accessor: data.CompileAccessor[Child](),
		actions:  action.NewRegistry(),
	}
	builder := table.NewBuilder[Child]("rel_" + rm.RelationKey)
	if rm.BuildTable != nil {
		b.tableBP = rm.BuildTable(builder)
	} else {
		b.tableBP = builder.Build()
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
	return b
}

// repositoryKind returns the relationship kind that repo names, or an empty string.
func repositoryKind(repo any) string {
	if r, ok := repo.(interface{ Kind() string }); ok {
		return r.Kind()
	}
	return ""
}

func (b *boundRelationManager[Parent, Child]) Key() string              { return b.rm.RelationKey }
func (b *boundRelationManager[Parent, Child]) RelationshipType() string { return b.rm.Kind }

func (b *boundRelationManager[Parent, Child]) Title(ctx context.Context) string {
	panel, _ := CurrentPanel(ctx)
	return panel.text(b.label())
}

func (b *boundRelationManager[Parent, Child]) label() string {
	return cmp.Or(b.rm.Label, humanizeSlug(b.rm.RelationKey))
}

func (b *boundRelationManager[Parent, Child]) CanViewForParent(ctx context.Context, parent any) bool {
	if b.rm.CanView == nil {
		return true
	}
	typed, ok := parent.(Parent)
	return ok && b.rm.CanView(ctx, typed)
}

// parent returns the parent record of the request.
func (b *boundRelationManager[Parent, Child]) parent(ctx context.Context) (Parent, bool) {
	record, _ := CurrentParentRecord(ctx)
	parent, ok := record.(Parent)
	return parent, ok
}

// repository returns the children of the parent record of the request.
func (b *boundRelationManager[Parent, Child]) repository(ctx context.Context) (data.Repository[Child], error) {
	if parent, ok := b.parent(ctx); ok {
		if b.rm.ForParent != nil {
			if repo := b.rm.ForParent(parent); repo != nil {
				return repo, nil
			}
		}
		if binder, ok := b.rm.Repo.(data.ParentBinder[Parent, Child]); ok {
			return binder.BindParent(parent), nil
		}
	}
	if b.rm.Repo == nil {
		return nil, fmt.Errorf("filago: relation %s has no repository", b.rm.RelationKey)
	}
	if b.rm.ForeignKey == "" {
		return b.rm.Repo, nil
	}
	return &parentScopedRepo[Child]{
		inner:      b.rm.Repo,
		foreignKey: b.rm.ForeignKey,
		parentKey:  CurrentParentKey(ctx),
		tenantID:   CurrentTenantID(ctx),
	}, nil
}

func (b *boundRelationManager[Parent, Child]) findIncludingTrashed(ctx context.Context, key string) (child Child, trashed bool, err error) {
	if key == "" {
		return child, false, data.ErrNotFound
	}
	repo, err := b.repository(ctx)
	if err != nil {
		return child, false, err
	}
	return data.FindIncludingTrashed(ctx, repo, key, CurrentTenantID(ctx))
}

func (b *boundRelationManager[Parent, Child]) LoadRecord(ctx context.Context, key string) (any, error) {
	child, _, err := b.findIncludingTrashed(ctx, key)
	if err != nil {
		return nil, err
	}
	return child, nil
}

// EvalContext implements RecordSource.
func (b *boundRelationManager[Parent, Child]) EvalContext(ctx context.Context, op, recordKey string, record any) *schema.EvalContext {
	ec := newEvalContext(ctx, op)
	ec.RecordKey = recordKey
	ec.Record = record
	return ec
}

func (b *boundRelationManager[Parent, Child]) ExecuteTable(ctx context.Context, params table.RequestParams) (wire.TablePayload, error) {
	repo, err := b.repository(ctx)
	if err != nil {
		return wire.TablePayload{}, err
	}
	params.TenantID = CurrentTenantID(ctx)
	params.EvalContext = b.EvalContext(ctx, tableOperation, "", nil)
	payload, records, err := table.ExecuteWithRecords(ctx, b.tableBP, repo, params)
	if err != nil {
		return wire.TablePayload{}, err
	}
	if !b.canReorder(ctx) {
		payload.Reorderable.Enabled = false
	}
	payload.HeaderActions = appendUniqueActions(payload.HeaderActions, b.tableActions(ctx, action.TargetHeader, "", nil)...)
	payload.BulkActions = appendUniqueActions(payload.BulkActions, b.tableActions(ctx, action.TargetBulk, "", nil)...)
	for i, record := range records {
		row := &payload.Rows[i]
		row.Actions = appendUniqueActions(row.Actions, b.tableActions(ctx, action.TargetRow, row.Key, record)...)
	}
	return payload, nil
}

func (b *boundRelationManager[Parent, Child]) tableActions(ctx context.Context, target action.ActionTarget, recordKey string, record any) []wire.ActionDescriptor {
	return b.actions.Descriptors(b.EvalContext(ctx, tableOperation, recordKey, record), func(act *action.Action) bool {
		return act.Target == target
	})
}

func (b *boundRelationManager[Parent, Child]) ResolveAction(_ context.Context, stack []wire.MountFrame) (*action.Action, error) {
	return b.actions.Resolve(stack)
}

func (b *boundRelationManager[Parent, Child]) MutateTableCell(ctx context.Context, req wire.TableCellMutationRequest) table.CellMutationResult {
	repo, err := b.repository(ctx)
	if err != nil {
		return table.CellMutationResult{Status: http.StatusInternalServerError, Err: err}
	}
	ec := b.EvalContext(ctx, tableOperation, req.RecordKey, nil)
	return table.MutateCell(ec, b.tableBP, repo, ec.TenantID, req, func(child Child) bool {
		return b.permitsChild(ctx, b.rm.CanEdit, child)
	})
}

// canReorder reports whether the user can change the order of the table. ReorderTable also
// checks CanEdit for each record that moves.
func (b *boundRelationManager[Parent, Child]) canReorder(ctx context.Context) bool {
	return b.rm.CanEdit != nil || ParentCanUpdate(ctx)
}

func (b *boundRelationManager[Parent, Child]) ReorderTable(ctx context.Context, orderedKeys []string) error {
	if !b.canReorder(ctx) {
		return errForbidden
	}
	column, err := reorderColumn(b.tableBP)
	if err != nil {
		return err
	}
	return inTransaction(ctx, func(ctx context.Context) error {
		repo, err := b.repository(ctx)
		if err != nil {
			return err
		}
		tenantID := CurrentTenantID(ctx)
		for _, key := range orderedKeys {
			child, err := repo.Find(ctx, key, tenantID)
			if err != nil {
				return err
			}
			if !b.permitsChild(ctx, b.rm.CanEdit, child) {
				return errForbidden
			}
		}
		return repo.Reorder(ctx, column, orderedKeys, tenantID)
	})
}

func (b *boundRelationManager[Parent, Child]) ResolveBulkKeys(ctx context.Context, query *wire.TableQueryState) ([]string, error) {
	repo, err := b.repository(ctx)
	if err != nil {
		return nil, err
	}
	return data.CollectMatchingKeys(ctx, repo, bulkQuerySpec(b.tableBP, CurrentTenantID(ctx), query), 0)
}

// FilterAuthorizedBulkKeys implements RecordSource. A user who can see the relation can see
// all of its records.
func (b *boundRelationManager[Parent, Child]) FilterAuthorizedBulkKeys(ctx context.Context, keys []string) ([]string, error) {
	return knownKeys(keys, func(key string) error {
		_, _, err := b.findIncludingTrashed(ctx, key)
		return err
	})
}

// SearchFilterOptions implements RecordSource.
func (b *boundRelationManager[Parent, Child]) SearchFilterOptions(ec *schema.EvalContext, path, search string) ([]wire.SelectOption, error) {
	return b.tableBP.SearchFilterOptions(ec, path, search)
}

// permits calls check for the parent record. Without a check, the user needs permission to
// update the parent.
func (b *boundRelationManager[Parent, Child]) permits(ctx context.Context, check func(context.Context, Parent) bool) bool {
	if check == nil {
		return ParentCanUpdate(ctx)
	}
	parent, ok := b.parent(ctx)
	return ok && check(ctx, parent)
}

// permitsChild is permits for a change of one child.
func (b *boundRelationManager[Parent, Child]) permitsChild(ctx context.Context, check func(context.Context, Parent, Child) bool, child Child) bool {
	if check == nil {
		return ParentCanUpdate(ctx)
	}
	parent, ok := b.parent(ctx)
	return ok && check(ctx, parent, child)
}

// registerActions adds the actions of the RelationManager, and the actions that its other fields
// make possible. One of its actions replaces a built-in action with the same name. Users see the
// actions in this order, so that the actions that remove a record come last.
func (b *boundRelationManager[Parent, Child]) registerActions() {
	if b.formBP != nil {
		b.actions.Add(b.createAction())
	}
	if b.infolistBP != nil {
		b.actions.Add(action.ViewAction().
			WithSchema(b.infolistBP).
			WithModalHeadingFn(b.recordHeading("ui.view_record")).
			AsReadOnly().
			WithAuthorize(func(ec *schema.EvalContext) bool {
				_, err := b.actionRecord(ec)
				return err == nil
			}).
			WithFillForm(b.fillFromRecord))
	}
	if b.formBP != nil {
		b.actions.Add(b.editAction())
	}
	b.actions.Add(b.rm.Actions...)

	attach, detach := b.rm.AttachFn, b.rm.DetachFn
	if repo, ok := b.rm.Repo.(data.PivotRepository[Parent, Child]); ok && b.repositoryDoes("belongs_to_many", "morph_to_many", "morphed_by_many") {
		if attach == nil {
			attach = repo.Attach
		}
		if detach == nil {
			detach = repo.Detach
		}
	}
	if attach != nil {
		b.actions.AddMissing(b.linkAction(action.AttachAction(), b.pivotBP, b.rm.CanAttach, "Record attached", attach))
	}
	if detach != nil {
		b.actions.AddMissing(
			b.childAction(action.DetachAction(), b.rm.CanDetach, "Record detached", detach),
			b.bulkAction(action.DetachBulkAction, b.rm.CanDetach, detach),
		)
	}

	associate, dissociate := b.rm.AssociateFn, b.rm.DissociateFn
	if repo, ok := b.rm.Repo.(data.AssociateRepository[Parent, Child]); ok && b.repositoryDoes("has_many", "has_one", "morph_many", "morph_one") {
		if associate == nil {
			associate = repo.Associate
		}
		if dissociate == nil {
			dissociate = repo.Dissociate
		}
	}
	if associate != nil {
		link := func(ctx context.Context, parent Parent, childKey string, _ map[string]any) error {
			return associate(ctx, parent, childKey)
		}
		b.actions.AddMissing(b.linkAction(action.AssociateAction(), nil, b.rm.CanAssociate, "Record associated", link))
	}
	if dissociate != nil {
		b.actions.AddMissing(
			b.childAction(action.DissociateAction(), b.rm.CanDissociate, "Record dissociated", dissociate),
			b.bulkAction(action.DissociateBulkAction, b.rm.CanDissociate, dissociate),
		)
	}
	if b.formBP != nil || b.rm.CanDelete != nil {
		b.actions.AddMissing(b.childAction(action.DeleteAction(), b.rm.CanDelete, "Record deleted", func(ctx context.Context, _ Parent, key string) error {
			repo, err := b.repository(ctx)
			if err != nil {
				return err
			}
			return repo.Delete(ctx, key, CurrentTenantID(ctx))
		}))
	}
}

// repositoryDoes reports whether the relationship of the repository is one of kinds. One
// repository type can implement the operations of every kind, and support only some of them.
// A repository that names no kind supports the operations that it implements.
func (b *boundRelationManager[Parent, Child]) repositoryDoes(kinds ...string) bool {
	kind := repositoryKind(b.rm.Repo)
	return kind == "" || slices.Contains(kinds, kind)
}

func (b *boundRelationManager[Parent, Child]) createAction() *action.Action {
	return action.CreateAction().
		WithSchema(b.formBP).
		WithModalHeadingFn(b.recordHeading("ui.create_record")).
		WithAuthorize(func(ec *schema.EvalContext) bool { return b.permits(ec.Ctx, b.rm.CanCreate) }).
		WithRun(func(ec *schema.EvalContext, state map[string]any) (action.Outcome, error) {
			return relationOutcome("Record created", b.change(ec.Ctx, func(ctx context.Context, repo data.Repository[Child]) error {
				var child Child
				if err := b.fill(ctx, repo, &child, state); err != nil {
					return err
				}
				return repo.Create(ctx, &child)
			}))
		})
}

func (b *boundRelationManager[Parent, Child]) editAction() *action.Action {
	return action.EditAction().
		WithSchema(b.formBP).
		WithModalHeadingFn(b.recordHeading("ui.edit_record")).
		WithAuthorize(b.childAuthorizer(b.rm.CanEdit)).
		WithFillForm(b.fillFromRecord).
		WithRun(func(ec *schema.EvalContext, state map[string]any) (action.Outcome, error) {
			return relationOutcome("Record saved", b.change(ec.Ctx, func(ctx context.Context, repo data.Repository[Child]) error {
				child, err := repo.Find(ctx, ec.RecordKey, CurrentTenantID(ctx))
				if err != nil {
					return err
				}
				if err := b.fill(ctx, repo, &child, state); err != nil {
					return err
				}
				return repo.Update(ctx, &child)
			}))
		})
}

// change runs fn with the children of the parent record, in a transaction.
func (b *boundRelationManager[Parent, Child]) change(ctx context.Context, fn func(context.Context, data.Repository[Child]) error) error {
	return inTransaction(ctx, func(ctx context.Context) error {
		repo, err := b.repository(ctx)
		if err != nil {
			return err
		}
		return fn(ctx, repo)
	})
}

func (b *boundRelationManager[Parent, Child]) fill(ctx context.Context, repo data.Repository[Child], child *Child, state map[string]any) error {
	if err := b.accessor.Dehydrate(state, child, nil); err != nil {
		return err
	}
	return data.AssignTenant(repo, child, CurrentTenantID(ctx))
}

// actionRecord returns the child that an action is for.
func (b *boundRelationManager[Parent, Child]) actionRecord(ec *schema.EvalContext) (Child, error) {
	if child, ok := schema.RecordAs[Child](ec); ok {
		return child, nil
	}
	child, _, err := b.findIncludingTrashed(ec.Ctx, ec.RecordKey)
	return child, err
}

func (b *boundRelationManager[Parent, Child]) fillFromRecord(ec *schema.EvalContext) (map[string]any, error) {
	child, err := b.actionRecord(ec)
	if err != nil {
		return nil, err
	}
	return b.accessor.Hydrate(child)
}

func (b *boundRelationManager[Parent, Child]) recordHeading(key string) func(*schema.EvalContext) string {
	return func(ec *schema.EvalContext) string {
		panel, _ := CurrentPanel(ec.Ctx)
		return panel.recordMessage(key, naming.Singular(b.label()))
	}
}

func (b *boundRelationManager[Parent, Child]) childAuthorizer(check func(context.Context, Parent, Child) bool) func(*schema.EvalContext) bool {
	return func(ec *schema.EvalContext) bool {
		child, err := b.actionRecord(ec)
		return err == nil && b.permitsChild(ec.Ctx, check, child)
	}
}

// childAction returns act with a run function that applies change to one child.
func (b *boundRelationManager[Parent, Child]) childAction(
	act *action.Action, check func(context.Context, Parent, Child) bool, success string,
	change func(ctx context.Context, parent Parent, childKey string) error,
) *action.Action {
	return act.WithAuthorize(b.childAuthorizer(check)).
		WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
			parent, ok := b.parent(ec.Ctx)
			if !ok {
				return action.Halt(), data.ErrNotFound
			}
			return relationOutcome(success, inTransaction(ec.Ctx, func(ctx context.Context) error {
				return change(ctx, parent, ec.RecordKey)
			}))
		})
}

// bulkAction returns the action that newAction makes, which applies change to every selected
// child. It changes none of them when check denies one.
func (b *boundRelationManager[Parent, Child]) bulkAction(
	newAction func(chunkSize int, run func(*schema.EvalContext, []string) error) *action.Action,
	check func(context.Context, Parent, Child) bool,
	change func(ctx context.Context, parent Parent, childKey string) error,
) *action.Action {
	run := func(ec *schema.EvalContext, keys []string) error {
		parent, ok := b.parent(ec.Ctx)
		if !ok {
			return data.ErrNotFound
		}
		return inTransaction(ec.Ctx, func(ctx context.Context) error {
			for _, key := range keys {
				child, _, err := b.findIncludingTrashed(ctx, key)
				if err != nil {
					return err
				}
				if !b.permitsChild(ctx, check, child) {
					return action.ErrActionUnauthorized
				}
			}
			for _, key := range keys {
				if err := change(ctx, parent, key); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return newAction(oneChunk, run).WithAuthorize(func(ec *schema.EvalContext) bool {
		return check != nil || ParentCanUpdate(ec.Ctx)
	})
}

const linkedRecordField = "record_id"

// linkAction returns act with a form that selects an existing record, and the fields of
// extra. The run function gives link the key of the record and the values of extra.
func (b *boundRelationManager[Parent, Child]) linkAction(
	act *action.Action, extra *schema.Blueprint, check func(context.Context, Parent) bool, success string,
	link func(ctx context.Context, parent Parent, childKey string, values map[string]any) error,
) *action.Action {
	fields := []schema.Node{b.linkedRecordInput()}
	if extra != nil {
		fields = append(fields, extra.Nodes()...)
	}
	return act.AsHeader().
		WithSchema(schema.NewBlueprint(fields...)).
		WithAuthorize(func(ec *schema.EvalContext) bool { return b.permits(ec.Ctx, check) }).
		WithRun(func(ec *schema.EvalContext, state map[string]any) (action.Outcome, error) {
			parent, ok := b.parent(ec.Ctx)
			if !ok {
				return action.Halt(), data.ErrNotFound
			}
			childKey := strings.TrimSpace(convert.Display(state[linkedRecordField]))
			delete(state, linkedRecordField)
			err := inTransaction(ec.Ctx, func(ctx context.Context) error { return link(ctx, parent, childKey, state) })
			if errors.Is(err, data.ErrNotFound) {
				err = web.Errorf(http.StatusUnprocessableEntity, "%s", ec.Text("This record does not exist."))
			}
			return relationOutcome(success, err)
		})
}

// linkedRecordInput returns the field for the record to attach or associate. The user types
// the key when the RelationManager cannot search for records.
func (b *boundRelationManager[Parent, Child]) linkedRecordInput() *schema.Field {
	if b.rm.SearchAttachableOptions == nil {
		return schema.TextInput(linkedRecordField).Label("Record ID").Required()
	}
	search := func(ec *schema.EvalContext, text string) ([]wire.SelectOption, error) {
		parent, ok := b.parent(ec.Ctx)
		if !ok {
			return nil, data.ErrNotFound
		}
		return b.rm.SearchAttachableOptions(ec.Ctx, parent, text)
	}
	return schema.Select(linkedRecordField).Label("Record").Required().
		GetSearchResultsUsing(search).
		OptionsFn(func(ec *schema.EvalContext) []wire.SelectOption {
			options, err := search(ec, "")
			if err != nil {
				report.Error(ec.Ctx, fmt.Errorf("filago: load records for relation %s: %w", b.rm.RelationKey, err))
			}
			return options
		})
}

// relationOutcome is tableOutcome for the table of a relation manager.
func relationOutcome(success string, err error) (action.Outcome, error) {
	return changeOutcome("relation_managers", success, err)
}
