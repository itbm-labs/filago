package filago

import (
	"context"
	"maps"
	"math"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// recordCheck is a method of ResourcePolicy that takes a record, such as
// ResourcePolicy[T].Update.
type recordCheck[T any] func(policy ResourcePolicy[T], ctx context.Context, user PanelUser, record T) bool

// recordState selects the records that an action is for.
type recordState func(trashed bool) bool

func activeRecords(trashed bool) bool  { return !trashed }
func trashedRecords(trashed bool) bool { return trashed }
func allRecords(bool) bool             { return true }

// registerActions adds the actions of the resource, and the actions that Filago provides. An
// action of the resource with the same name replaces a built-in one. Users see the actions in
// this order, so that the actions that remove a record come last.
func (b *boundResource[T]) registerActions() {
	if b.modalMode {
		b.actions.Add(b.createAction(), b.viewAction(), b.editAction())
	}
	if r, ok := b.res.(ActionableResource); ok {
		b.actions.Add(r.Actions()...)
	}
	if b.replicable {
		b.actions.AddMissing(b.replicateAction())
	}
	softDeletes := data.SupportsSoftDeletes(b.res.Repository())
	if softDeletes {
		b.actions.AddMissing(
			b.recordAction(action.RestoreAction(), trashedRecords, ResourcePolicy[T].Restore, "Record restored", b.restore),
			b.bulkAction(action.BulkRestoreAction, trashedRecords, ResourcePolicy[T].Restore, b.restore),
		)
	}
	b.actions.AddMissing(
		b.recordAction(action.DeleteAction(), activeRecords, ResourcePolicy[T].Delete, "Record deleted", b.delete),
		b.bulkAction(action.BulkDeleteAction, activeRecords, ResourcePolicy[T].Delete, b.delete),
	)
	if softDeletes {
		b.actions.AddMissing(
			b.recordAction(action.ForceDeleteAction(), trashedRecords, ResourcePolicy[T].ForceDelete, "Record permanently deleted", b.forceDelete),
			b.bulkAction(action.BulkForceDeleteAction, trashedRecords, ResourcePolicy[T].ForceDelete, b.forceDelete),
		)
	}
}

// restrictToRecord shows act for the records in the given state, and permits it when check
// permits the operation for the record.
func (b *boundResource[T]) restrictToRecord(act *action.Action, state recordState, check recordCheck[T]) *action.Action {
	return act.
		WithVisible(func(ec *schema.EvalContext) bool {
			_, trashed, err := b.actionRecord(ec)
			return err == nil && state(trashed)
		}).
		WithAuthorize(func(ec *schema.EvalContext) bool {
			user, ok := CurrentUser(ec.Ctx)
			if !ok {
				return false
			}
			record, trashed, err := b.actionRecord(ec)
			return err == nil && state(trashed) && check(b.policy(ec.Ctx), ec.Ctx, user, record)
		})
}

// actionRecord returns the record of ec. The table and the action endpoints load the record
// before they evaluate an action, so it is rarely loaded here.
func (b *boundResource[T]) actionRecord(ec *schema.EvalContext) (record T, trashed bool, err error) {
	if record, ok := schema.RecordAs[T](ec); ok {
		return record, data.IsRecordTrashed(b.repository(ec.Ctx), record), nil
	}
	return b.findIncludingTrashed(ec.Ctx, ec.RecordKey)
}

// recordAction returns act with a run function that applies change to the record.
func (b *boundResource[T]) recordAction(act *action.Action, state recordState, check recordCheck[T], success string, change func(context.Context, T) error) *action.Action {
	return b.restrictToRecord(act, state, check).
		WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
			record, _, err := b.actionRecord(ec)
			if err != nil {
				return action.Halt(), err
			}
			return tableOutcome(success, inTransaction(ec.Ctx, func(ctx context.Context) error {
				return change(ctx, record)
			}))
		})
}

// oneChunk is the chunk size of the bulk actions that change all records or none.
const oneChunk = math.MaxInt

// bulkAction returns the action that newAction makes, which applies change to every selected
// record in the given state. It changes none of them when check denies one.
func (b *boundResource[T]) bulkAction(
	newAction func(chunkSize int, run func(*schema.EvalContext, []string) error) *action.Action,
	state recordState, check recordCheck[T], change func(context.Context, T) error,
) *action.Action {
	run := func(ec *schema.EvalContext, keys []string) error {
		user, ok := CurrentUser(ec.Ctx)
		if !ok {
			return action.ErrActionUnauthorized
		}
		return inTransaction(ec.Ctx, func(ctx context.Context) error {
			policy := b.policy(ctx)
			var records []T
			for _, key := range keys {
				record, trashed, err := b.findIncludingTrashed(ctx, key)
				if err != nil {
					return err
				}
				if !state(trashed) {
					continue
				}
				if !check(policy, ctx, user, record) {
					return action.ErrActionUnauthorized
				}
				records = append(records, record)
			}
			for _, record := range records {
				if err := change(ctx, record); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return newAction(oneChunk, run).WithAuthorize(func(ec *schema.EvalContext) bool {
		user, ok := CurrentUser(ec.Ctx)
		return ok && b.policy(ec.Ctx).ViewAny(ec.Ctx, user)
	})
}

func (b *boundResource[T]) replicateAction() *action.Action {
	canReplicate := func(policy ResourcePolicy[T], ctx context.Context, user PanelUser, record T) bool {
		return policy.Create(ctx, user) && policy.View(ctx, user, record)
	}
	act := action.ReplicateAction().RequiresConfirmation("Replicate record", "Create a duplicate of this record?")
	return b.recordAction(act, activeRecords, canReplicate, "Record replicated", b.replicate)
}

func (b *boundResource[T]) createAction() *action.Action {
	return b.withFormActions(action.CreateAction()).
		WithSchema(b.formBP).
		WithModalHeadingFn(b.recordHeading("ui.create_record")).
		WithAuthorize(func(ec *schema.EvalContext) bool {
			user, ok := CurrentUser(ec.Ctx)
			return ok && b.policy(ec.Ctx).Create(ec.Ctx, user)
		}).
		WithRun(func(ec *schema.EvalContext, state map[string]any) (action.Outcome, error) {
			return tableOutcome("Created successfully", inTransaction(ec.Ctx, func(ctx context.Context) error {
				_, err := b.create(ctx, state)
				return err
			}))
		})
}

func (b *boundResource[T]) editAction() *action.Action {
	act := b.withFormActions(action.EditAction()).
		WithSchema(b.formBP).
		WithModalHeadingFn(b.recordHeading("ui.edit_record")).
		WithFillForm(b.fillFromRecord).
		WithRun(func(ec *schema.EvalContext, state map[string]any) (action.Outcome, error) {
			return tableOutcome("Saved changes", inTransaction(ec.Ctx, func(ctx context.Context) error {
				return b.update(ctx, ec.RecordKey, state)
			}))
		})
	return b.restrictToRecord(act, activeRecords, ResourcePolicy[T].Update)
}

func (b *boundResource[T]) viewAction() *action.Action {
	act := action.ViewAction().
		WithSchema(b.viewSchema()).
		WithModalHeadingFn(b.recordHeading("ui.view_record")).
		AsReadOnly().
		WithFillForm(b.fillFromRecord)
	return b.restrictToRecord(act, allRecords, ResourcePolicy[T].View)
}

// withFormActions gives act the actions of the form fields.
func (b *boundResource[T]) withFormActions(act *action.Action) *action.Action {
	maps.Insert(act.SubActions, b.formActions.All())
	return act
}

func (b *boundResource[T]) recordHeading(key string) func(*schema.EvalContext) string {
	return func(ec *schema.EvalContext) string { return b.recordLabel(ec.Ctx, key) }
}

func (b *boundResource[T]) fillFromRecord(ec *schema.EvalContext) (map[string]any, error) {
	record, _, err := b.actionRecord(ec)
	if err != nil {
		return nil, err
	}
	return b.hydrate(ec.Ctx, record)
}

// tableOutcome closes the modal, loads the table again, and shows the message success. An
// error keeps the modal open.
func tableOutcome(success string, err error) (action.Outcome, error) {
	return changeOutcome("table", success, err)
}

func changeOutcome(reload, success string, err error) (action.Outcome, error) {
	if err != nil {
		return action.Halt(), err
	}
	return action.Close().WithReload(reload).WithNotification(notify.Success(success).Build()), nil
}

// ResolveAction finds the action for stack. The create and edit pages are not actions, so an
// action of one of their form fields has a stack that starts at the action itself, or at a
// frame that names the page.
func (b *boundResource[T]) ResolveAction(_ context.Context, stack []wire.MountFrame) (*action.Action, error) {
	act, err := b.actions.Resolve(stack)
	if err == nil {
		return act, nil
	}
	if len(stack) > 1 && (stack[0].Action == "create" || stack[0].Action == "edit") {
		stack = stack[1:]
		if act, err := b.actions.Resolve(stack); err == nil {
			return act, nil
		}
	}
	if act, formErr := b.formActions.Resolve(stack); formErr == nil {
		return act, nil
	}
	return nil, err
}

// tableActions returns the actions of the table for target. A row action without a Visible
// function is for active records only.
func (b *boundResource[T]) tableActions(ctx context.Context, target action.ActionTarget, recordKey string, record any) []wire.ActionDescriptor {
	ec := b.EvalContext(ctx, tableOperation, recordKey, record)
	typed, isRecord := record.(T)
	trashed := isRecord && data.IsRecordTrashed(b.repository(ctx), typed)
	return b.actions.Descriptors(ec, func(act *action.Action) bool {
		return act.Target == target && (!trashed || act.Visible != nil)
	})
}

// pageActions returns the actions for the header of a create, view, or edit page.
func (b *boundResource[T]) pageActions(ec *schema.EvalContext) []wire.ActionDescriptor {
	return b.actions.Descriptors(ec, func(act *action.Action) bool {
		switch act.Target {
		case action.TargetHeader:
			return act.Name != "create"
		case action.TargetRow:
			return ec.Record != nil && act.Name != ec.Operation
		}
		return false
	})
}

// appendUniqueActions appends the actions of src whose names are not in dst.
func appendUniqueActions(dst []wire.ActionDescriptor, src ...wire.ActionDescriptor) []wire.ActionDescriptor {
	names := make(map[string]struct{}, len(dst)+len(src))
	var collect func(actions []wire.ActionDescriptor)
	collect = func(actions []wire.ActionDescriptor) {
		for _, act := range actions {
			names[act.Name] = struct{}{}
			collect(act.Group)
		}
	}
	collect(dst)
	for _, act := range src {
		if _, exists := names[act.Name]; !exists {
			names[act.Name] = struct{}{}
			dst = append(dst, act)
		}
	}
	return dst
}
