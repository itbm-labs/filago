package filago

import (
	"context"
	"errors"

	"go.laravel.com/db"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

// EvalContext implements RecordSource.
func (b *boundResource[T]) EvalContext(ctx context.Context, op, recordKey string, record any) *schema.EvalContext {
	ec := newEvalContext(ctx, op)
	ec.TenantID = b.tenantID(ctx)
	ec.RecordKey = recordKey
	ec.Record = record
	return ec
}

// ResolveSchema implements RegisteredResource.
func (b *boundResource[T]) ResolveSchema(ctx context.Context, op string, recordKey string) (*schema.Blueprint, map[string]any, any, error) {
	bp := b.formBP
	if op == "view" {
		bp = b.viewSchema()
	}
	if recordKey == "" {
		return bp, make(map[string]any), nil, nil
	}
	record, _, err := b.findIncludingTrashed(ctx, recordKey)
	if err != nil {
		return nil, nil, nil, err
	}
	state, err := b.hydrate(ctx, record)
	return bp, state, record, err
}

func (b *boundResource[T]) MutateTableCell(ctx context.Context, req wire.TableCellMutationRequest) table.CellMutationResult {
	user, ok := CurrentUser(ctx)
	ec := b.EvalContext(ctx, tableOperation, req.RecordKey, nil)
	return table.MutateCell(ec, b.tableBP, b.repository(ctx), ec.TenantID, req, func(record T) bool {
		return ok && b.policy(ctx).Update(ctx, user, record)
	})
}

func (b *boundResource[T]) ReorderTable(ctx context.Context, orderedKeys []string) error {
	user, ok := CurrentUser(ctx)
	if !ok || !b.policy(ctx).Reorder(ctx, user) {
		return errForbidden
	}
	column, err := reorderColumn(b.tableBP)
	if err != nil {
		return err
	}
	return inTransaction(ctx, func(ctx context.Context) error {
		return b.repository(ctx).Reorder(ctx, column, orderedKeys, b.tenantID(ctx))
	})
}

func reorderColumn(bp *table.Blueprint) (string, error) {
	cfg := bp.ReorderConfig()
	if !cfg.Enabled || cfg.Column == "" {
		return "", errPageNotFound
	}
	return cfg.Column, nil
}

func (b *boundResource[T]) ResolveBulkKeys(ctx context.Context, query *wire.TableQueryState) ([]string, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, action.ErrActionUnauthorized
	}
	policy := b.policy(ctx)
	var keys []string
	spec := bulkQuerySpec(b.tableBP, b.tenantID(ctx), query)
	err := data.EachMatchingRecord(ctx, b.repository(ctx), spec, func(key string, record T) error {
		if !policy.View(ctx, user, record) {
			return action.ErrActionUnauthorized
		}
		keys = append(keys, key)
		return nil
	})
	return keys, err
}

// bulkQuerySpec returns the query for all records that match the table state. The order
// of the records has no effect on a bulk action, so the query uses the key order.
func bulkQuerySpec(bp *table.Blueprint, tenantID string, query *wire.TableQueryState) data.QuerySpec {
	spec, _, _, _ := bp.BuildQuerySpec(queryStateToRequestParams(tenantID, query))
	spec.Sorts = nil
	spec.PerPage = 0
	return spec
}

func (b *boundResource[T]) FilterAuthorizedBulkKeys(ctx context.Context, keys []string) ([]string, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, action.ErrActionUnauthorized
	}
	policy := b.policy(ctx)
	return knownKeys(keys, func(key string) error {
		record, _, err := b.findIncludingTrashed(ctx, key)
		if err == nil && !policy.View(ctx, user, record) {
			return action.ErrActionUnauthorized
		}
		return err
	})
}

// SearchFilterOptions implements RecordSource.
func (b *boundResource[T]) SearchFilterOptions(ec *schema.EvalContext, path, search string) ([]wire.SelectOption, error) {
	return b.tableBP.SearchFilterOptions(ec, path, search)
}

func (b *boundResource[T]) hydrate(ctx context.Context, record T) (map[string]any, error) {
	state, err := b.accessor.Hydrate(record)
	if err != nil {
		return nil, err
	}
	if mutate := b.res.Hooks().MutateFormDataBeforeFill; mutate != nil {
		return mutate(ctx, record, state)
	}
	return state, nil
}

// create saves a new record with the form values in state.
func (b *boundResource[T]) create(ctx context.Context, state map[string]any) (T, error) {
	var record T
	hooks := b.res.Hooks()
	if hooks.MutateFormDataBeforeCreate != nil {
		var err error
		if state, err = hooks.MutateFormDataBeforeCreate(ctx, state); err != nil {
			return record, err
		}
	}
	if err := b.fill(ctx, &record, state); err != nil {
		return record, err
	}
	if hooks.BeforeCreate != nil {
		if err := hooks.BeforeCreate(ctx, &record); err != nil {
			return record, err
		}
	}
	if err := b.repository(ctx).Create(ctx, &record); err != nil {
		return record, err
	}
	if hooks.AfterCreate != nil {
		return record, hooks.AfterCreate(ctx, record)
	}
	return record, nil
}

// update saves the form values in state to an existing record.
func (b *boundResource[T]) update(ctx context.Context, key string, state map[string]any) error {
	record, err := b.find(ctx, key)
	if err != nil {
		return err
	}
	hooks := b.res.Hooks()
	if hooks.MutateFormDataBeforeSave != nil {
		if state, err = hooks.MutateFormDataBeforeSave(ctx, record, state); err != nil {
			return err
		}
	}
	if err := b.fill(ctx, &record, state); err != nil {
		return err
	}
	if hooks.BeforeSave != nil {
		if err := hooks.BeforeSave(ctx, &record); err != nil {
			return err
		}
	}
	if err := b.repository(ctx).Update(ctx, &record); err != nil {
		return err
	}
	if hooks.AfterSave != nil {
		return hooks.AfterSave(ctx, record)
	}
	return nil
}

// fill writes state to record and puts the record in the active tenant.
func (b *boundResource[T]) fill(ctx context.Context, record *T, state map[string]any) error {
	if err := b.accessor.Dehydrate(state, record, nil); err != nil {
		return err
	}
	return data.AssignTenant(b.repository(ctx), record, b.tenantID(ctx))
}

func (b *boundResource[T]) delete(ctx context.Context, record T) error {
	hooks := b.res.Hooks()
	if hooks.BeforeDelete != nil {
		if err := hooks.BeforeDelete(ctx, record); err != nil {
			return err
		}
	}
	repo := b.repository(ctx)
	if err := repo.Delete(ctx, repo.KeyOf(record), b.tenantID(ctx)); err != nil {
		return err
	}
	if hooks.AfterDelete != nil {
		return hooks.AfterDelete(ctx, record)
	}
	return nil
}

func (b *boundResource[T]) restore(ctx context.Context, record T) error {
	repo := b.repository(ctx)
	return repo.Restore(ctx, repo.KeyOf(record), b.tenantID(ctx))
}

func (b *boundResource[T]) forceDelete(ctx context.Context, record T) error {
	repo := b.repository(ctx)
	return repo.ForceDelete(ctx, repo.KeyOf(record), b.tenantID(ctx))
}

func (b *boundResource[T]) replicate(ctx context.Context, record T) error {
	repo := b.repository(ctx)
	replica, err := data.Replicate(repo, record)
	if err != nil {
		return err
	}
	if r, ok := b.res.(ReplicateMutator[T]); ok {
		if err := r.MutateRecordBeforeReplicate(ctx, &replica); err != nil {
			return err
		}
	}
	if err := data.AssignTenant(repo, &replica, b.tenantID(ctx)); err != nil {
		return err
	}
	return repo.Create(ctx, &replica)
}

// knownKeys returns the keys without duplicates and without the ones that check does not find.
// Any other error of check stops it.
func knownKeys(keys []string, check func(key string) error) ([]string, error) {
	seen := make(map[string]struct{}, len(keys))
	known := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, duplicate := seen[key]; duplicate || key == "" {
			continue
		}
		seen[key] = struct{}{}
		switch err := check(key); {
		case err == nil:
			known = append(known, key)
		case !errors.Is(err, data.ErrNotFound):
			return nil, err
		}
	}
	return known, nil
}

// inTransaction runs change in a database transaction when the panel uses them and the
// application has a database.
func inTransaction(ctx context.Context, change func(context.Context) error) error {
	if panel, ok := CurrentPanel(ctx); ok && panel.DatabaseTransactionsEnabled() && hasDatabase(ctx) {
		return db.Transaction(ctx, change)
	}
	return change(ctx)
}

// hasDatabase reports whether ctx has a database connection. The db package has no way to ask
// for one: db.From panics without an application.
func hasDatabase(ctx context.Context) (ok bool) {
	defer func() { _ = recover() }()
	return db.From(ctx) != nil
}
