// Package data defines Filago's decoupled data persistence contracts:
// Repository[T], QuerySpec, PageResult[T], boot-compiled FieldAccessor[T],
// and a thread-safe in-memory Repository[T] implementation.
package data

import (
	"context"
	"errors"
)

var (
	// ErrNotFound indicates a requested record does not exist (or is outside tenant scope).
	ErrNotFound = errors.New("filago/data: record not found")
	// ErrInvalidColumn indicates a query referenced a column not in the server allow-list.
	ErrInvalidColumn = errors.New("filago/data: invalid or disallowed column")
)

// SortSpec describes one column ordering directive.
type SortSpec struct {
	Column    string
	Direction string // "asc" | "desc"
}

// FilterClause describes a single predicate or a nested AND/OR QueryBuilder group.
type FilterClause struct {
	Key      string
	Operator string // "eq", "neq", "gt", "gte", "lt", "lte", "in", "contains", "between", "null", "not_null"
	Value    any
	Children []FilterClause // Nested QueryBuilder AND/OR groups
	Combiner string         // "and" | "or"
}

// RelationAggregate requests a relationship-level count, sum, avg, min, max, or exists column
// loaded natively via go.laravel.com/model.
type RelationAggregate struct {
	Relation string
	Column   string
	Func     string // "count" | "sum" | "avg" | "min" | "max" | "exists"
}

// QuerySpec carries server-validated query inputs passed to Repository[T].Paginate.
type QuerySpec struct {
	TenantID       string
	TabKey         string
	Search         string
	SearchColumns  []string
	Filters        []FilterClause
	Sorts          []SortSpec
	GroupBy        string
	Pagination     string // "offset" | "cursor"
	Page           int
	PerPage        int
	Cursor         string
	Trashed        string // "" | "with" | "only"
	EagerLoads     []string
	WithCounts     []string
	WithAggregates []RelationAggregate
}

// AggregateRequest requests a column-level summary aggregate alongside a paginated query.
type AggregateRequest struct {
	Column string
	Func   string // "sum" | "avg" | "count" | "min" | "max"
}

// PageResult holds a page of records together with pagination metadata and column summaries.
type PageResult[T any] struct {
	Items      []T
	Total      int64
	Page       int
	PerPage    int
	NextCursor string
	Summaries  map[string]map[string]any // columnKey -> summarizerKey -> value
}

// Repository abstracts CRUD, filtering, pagination, soft-delete lifecycle, and reordering
// away from any concrete ORM or storage backend.
type Repository[T any] interface {
	KeyOf(record T) string
	Find(ctx context.Context, key string, tenantID string) (T, error)
	Paginate(ctx context.Context, spec QuerySpec, aggregates []AggregateRequest) (PageResult[T], error)
	Create(ctx context.Context, record *T) error
	Update(ctx context.Context, record *T) error
	Delete(ctx context.Context, key string, tenantID string) error
	Restore(ctx context.Context, key string, tenantID string) error
	ForceDelete(ctx context.Context, key string, tenantID string) error
	Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error
}

// TrashedFinder is optionally implemented by Repository[T] backends supporting soft deletes
// so Restore, ForceDelete, and trashed row inspection can locate and identify soft-deleted records.
type TrashedFinder[T any] interface {
	FindTrashed(ctx context.Context, key string, tenantID string) (record T, isTrashed bool, err error)
	IsTrashed(record T) bool
}

// PivotRepository is optionally implemented by many-to-many relation backends
// (BelongsToMany, MorphToMany) to support Attach, Detach, and Sync operations.
type PivotRepository[Parent, Child any] interface {
	Attach(ctx context.Context, parent Parent, childKey string, pivot map[string]any) error
	Detach(ctx context.Context, parent Parent, childKey string) error
	Sync(ctx context.Context, parent Parent, childKeys []string) error
}

// AssociateRepository is optionally implemented by one-to-many / morph-many relation
// backends to support Associate and Dissociate operations.
type AssociateRepository[Parent, Child any] interface {
	Associate(ctx context.Context, parent Parent, childKey string) error
	Dissociate(ctx context.Context, parent Parent, childKey string) error
}

// FindIncludingTrashed locates a record by key even when soft-deleted if repo implements TrashedFinder[T].
func FindIncludingTrashed[T any](ctx context.Context, repo Repository[T], key string, tenantID string) (T, bool, error) {
	if tf, ok := repo.(TrashedFinder[T]); ok {
		return tf.FindTrashed(ctx, key, tenantID)
	}
	rec, err := repo.Find(ctx, key, tenantID)
	return rec, false, err
}

// IsRecordTrashed reports whether rec is currently soft-deleted.
func IsRecordTrashed[T any](repo Repository[T], rec T) bool {
	if tf, ok := repo.(TrashedFinder[T]); ok {
		return tf.IsTrashed(rec)
	}
	val, exists := ReadPath(rec, "deleted_at")
	return exists && !isNilValue(val)
}

// FieldAccessor maps dot-notation schema paths (e.g., "address.city") to typed
// struct fields using compiled reflect struct index paths built once at Panel boot.
type FieldAccessor[T any] interface {
	Hydrate(record T) (map[string]any, error)
	Dehydrate(state map[string]any, target *T, allowedPaths map[string]struct{}) error
}
