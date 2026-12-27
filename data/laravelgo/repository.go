// Package laravelgo implements Filago's data.Repository[T] backed by Official Laravel Go's
// go.laravel.com/model ORM and go.laravel.com/task concurrent summaries.
package laravelgo

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
)

// ErrNotFound re-exports data.ErrNotFound for callers importing laravelgo directly.
var ErrNotFound = data.ErrNotFound

// Config configures a Laravel Go model-backed data.Repository[T].
type Config[T any] struct {
	// KeyOf extracts the string primary key from a model value. Defaults to reading KeyColumn.
	KeyOf func(T) string
	// KeyColumn is the SQL primary key column (default "id").
	KeyColumn string
	// TenantColumn enables automatic multi-tenant WHERE scoping (e.g. "tenant_id").
	TenantColumn string
	// SoftDeleteColumn enables soft deletes via a nullable timestamp column (e.g. "deleted_at").
	SoftDeleteColumn string
	// AllowedColumns strictly allow-lists client-accessible sort, filter, search, and aggregate columns.
	// When nil, automatically derived from database-mapped struct fields on T.
	AllowedColumns map[string]struct{}
	// SearchColumns lists columns searched when QuerySpec.Search is non-empty.
	SearchColumns []string
	// TabScopes maps ListRecords tab keys to query modifiers.
	TabScopes map[string]func(*model.Builder[T]) *model.Builder[T]
	// BaseScope limits the records that the repository can read, change, and delete. Its
	// conditions are grouped, so an OR condition cannot widen the tenant scope.
	BaseScope func(*model.Builder[T]) *model.Builder[T]
}

// Repository adapts go.laravel.com/model.Query[T] to Filago's data.Repository[T]
// and data.TrashedFinder[T] contracts.
type Repository[T any] struct {
	rows[T]
}

// New constructs an immutable Laravel Go ORM Repository[T].
func New[T any](cfg Config[T]) *Repository[T] {
	return &Repository[T]{rows: newRows(rows[T]{
		keyOf:            cfg.KeyOf,
		keyColumn:        cfg.KeyColumn,
		tenantColumn:     cfg.TenantColumn,
		softDeleteColumn: cfg.SoftDeleteColumn,
		allowedColumns:   cfg.AllowedColumns,
		searchColumns:    cfg.SearchColumns,
		tabScopes:        cfg.TabScopes,
		baseScope:        cfg.BaseScope,
	})}
}

func (r *Repository[T]) query(tenantID, trashed string) *model.Builder[T] {
	return r.scope(model.Query[T](), tenantID, trashed)
}

// Find loads a single record scoped to tenantID (when configured) and excluding soft-deleted rows.
func (r *Repository[T]) Find(ctx context.Context, key string, tenantID string) (T, error) {
	return r.first(ctx, r.query(tenantID, ""), key)
}

// FindTrashed loads a single record scoped to tenantID (when configured) regardless of
// soft-delete state, reporting whether the record is currently trashed.
func (r *Repository[T]) FindTrashed(ctx context.Context, key string, tenantID string) (T, bool, error) {
	record, err := r.first(ctx, r.query(tenantID, "with"), key)
	return record, err == nil && r.IsTrashed(record), err
}

// Paginate executes a server-validated query with optional relation counts/aggregates
// and concurrent column summaries via go.laravel.com/task.
func (r *Repository[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[T], error) {
	return r.paginate(ctx, r.query(spec.TenantID, spec.Trashed), spec, aggregates)
}

// Create inserts a new model record via model.Create.
func (r *Repository[T]) Create(ctx context.Context, record *T) error {
	if err := model.Create(ctx, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: create: %w", err)
	}
	return nil
}

// Update saves changes to an existing model record via model.Save. When TenantColumn is
// configured, the stored row must belong to the same tenant as record. If it does not,
// Update returns data.ErrNotFound and changes nothing.
func (r *Repository[T]) Update(ctx context.Context, record *T) error {
	if err := r.verifyTenant(ctx, *record); err != nil {
		return err
	}
	if err := model.Save(ctx, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: update: %w", err)
	}
	return nil
}

// verifyTenant returns data.ErrNotFound when the stored row belongs to another tenant than
// record.
func (r *Repository[T]) verifyTenant(ctx context.Context, record T) error {
	if r.tenantColumn == "" {
		return nil
	}
	tenant, ok := data.ReadPath(record, r.tenantColumn)
	if !ok || tenant == nil || reflect.ValueOf(tenant).IsZero() {
		// The caller works without a tenant, so there is no scope to check.
		return nil
	}
	_, err := r.first(ctx, model.Query[T]().WhereEq(r.tenantColumn, tenant), r.KeyOf(record))
	return err
}

// Delete soft-deletes (when SoftDeleteColumn is configured) or permanently deletes the record.
func (r *Repository[T]) Delete(ctx context.Context, key string, tenantID string) error {
	if r.softDeleteColumn == "" {
		return r.forceDelete(ctx, key, tenantID)
	}
	return r.softDelete(ctx, key, tenantID)
}

// Restore clears SoftDeleteColumn on a trashed record.
func (r *Repository[T]) Restore(ctx context.Context, key string, tenantID string) error {
	if r.softDeleteColumn == "" {
		return nil
	}
	return r.restore(ctx, key, tenantID)
}

// ForceDelete permanently removes a record matching key and tenantID.
func (r *Repository[T]) ForceDelete(ctx context.Context, key string, tenantID string) error {
	return r.forceDelete(ctx, key, tenantID)
}

// Reorder puts the records in the order of orderedKeys in one transaction. See data.MoveRows.
func (r *Repository[T]) Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error {
	return r.reorder(ctx, r.query(tenantID, "with"), column, orderedKeys, tenantID)
}
