// Package data defines Filago's decoupled data persistence contracts:
// Repository[T], QuerySpec, PageResult[T], boot-compiled FieldAccessor[T],
// and a thread-safe in-memory Repository[T] implementation.
package data

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

var (
	// ErrNotFound indicates a requested record does not exist (or is outside tenant scope).
	ErrNotFound = errors.New("filago/data: record not found")
	// ErrDuplicateKey indicates that another record has the key of a new record.
	ErrDuplicateKey = errors.New("filago/data: a record with this key already exists")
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
	Operator string // For example "eq", "contains", or "between"
	Value    any
	Children []FilterClause // Nested QueryBuilder AND/OR groups
	Combiner string         // "and" | "or"
}

// filterOperators are the operators of a FilterClause. An empty operator is "eq". A record with
// no value matches only "null", as in SQL.
var filterOperators = []string{
	"", "eq", "neq", "gt", "gte", "lt", "lte", "between", "in", "not_in", "null", "not_null",
	"contains", "not_contains", "starts_with", "ends_with",
	"date_eq", "date_gt", "date_lt", "is_true", "is_false",
}

// Validate returns ErrInvalidColumn when the operator does not exist, or when the value does
// not fit it.
func (c FilterClause) Validate() error {
	if !slices.Contains(filterOperators, c.Operator) {
		return fmt.Errorf("%w: filter operator %q", ErrInvalidColumn, c.Operator)
	}
	if _, _, ok := c.Bounds(); c.Operator == "between" && !ok {
		return fmt.Errorf("%w: filter %q needs two values", ErrInvalidColumn, c.Key)
	}
	return nil
}

// Bounds returns the two values of a "between" clause.
func (c FilterClause) Bounds() (low, high any, ok bool) {
	bounds := reflect.ValueOf(c.Value)
	if bounds.Kind() != reflect.Slice || bounds.Len() != 2 {
		return nil, nil, false
	}
	return bounds.Index(0).Interface(), bounds.Index(1).Interface(), true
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
	Summaries  map[string]map[string]any // Values by column and function. An aggregate of no records has no value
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
	// SoftDeletes reports whether Delete moves records to the trash. A repository type can
	// support soft deletes and have them turned off.
	SoftDeletes() bool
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

// ParentBinder is optionally implemented by the repositories of relation managers. BindParent
// returns a repository that holds only the children of parent.
type ParentBinder[Parent, Child any] interface {
	BindParent(parent Parent) Repository[Child]
}

// FindIncludingTrashed locates a record by key even when soft-deleted if repo implements TrashedFinder[T].
func FindIncludingTrashed[T any](ctx context.Context, repo Repository[T], key string, tenantID string) (T, bool, error) {
	if tf, ok := repo.(TrashedFinder[T]); ok {
		return tf.FindTrashed(ctx, key, tenantID)
	}
	rec, err := repo.Find(ctx, key, tenantID)
	return rec, false, err
}

// SupportsSoftDeletes reports whether repo keeps deleted records in a trash.
func SupportsSoftDeletes[T any](repo Repository[T]) bool {
	tf, ok := repo.(TrashedFinder[T])
	return ok && tf.SoftDeletes()
}

// IsRecordTrashed reports whether rec is currently soft-deleted.
func IsRecordTrashed[T any](repo Repository[T], rec T) bool {
	if tf, ok := repo.(TrashedFinder[T]); ok {
		return tf.IsTrashed(rec)
	}
	val, exists := ReadPath(rec, "deleted_at")
	return exists && !isNilValue(val)
}

// KeyColumnProvider is optionally implemented by Repository[T] backends to name the column
// of the primary key. Without this interface, the column is "id".
type KeyColumnProvider interface {
	KeyColumn() string
}

// Replicate returns a copy of record without the values that belong to one record: its key
// and its created_at and updated_at times. Values such as maps and slices are shared.
func Replicate[T any](repo Repository[T], record T) (T, error) {
	key := "id"
	if provider, ok := baseRepository(repo).(KeyColumnProvider); ok {
		key = provider.KeyColumn()
	}
	if err := WritePath(&record, key, nil); err != nil {
		return record, fmt.Errorf("filago/data: replicate: %w", err)
	}
	for _, column := range []string{"created_at", "updated_at"} {
		if err := WritePath(&record, column, nil); err != nil && !errors.Is(err, ErrInvalidColumn) {
			return record, fmt.Errorf("filago/data: replicate: %w", err)
		}
	}
	return record, nil
}

// baseRepository returns the repository below all wrappers, such as the one that limits the
// records to a parent.
func baseRepository[T any](repo Repository[T]) any {
	for {
		wrapper, ok := repo.(interface{ Unwrap() Repository[T] })
		if !ok {
			return repo
		}
		repo = wrapper.Unwrap()
	}
}

// FieldAccessor maps dot-notation schema paths (e.g., "address.city") to typed
// struct fields using compiled reflect struct index paths built once at Panel boot.
type FieldAccessor[T any] interface {
	Hydrate(record T) (map[string]any, error)
	Dehydrate(state map[string]any, target *T, allowedPaths map[string]struct{}) error
}
