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

// QuerySpec carries server-validated query inputs passed to Repository[T].Paginate.
type QuerySpec struct {
	TenantID      string
	TabKey        string
	Search        string
	SearchColumns []string
	Filters       []FilterClause
	Sorts         []SortSpec
	GroupBy       string
	Pagination    string // "offset" | "cursor"
	Page          int
	PerPage       int
	Cursor        string
	Trashed       string // "" | "with" | "only"
	EagerLoads    []string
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

// FieldAccessor maps dot-notation schema paths (e.g., "address.city") to typed
// struct fields using compiled reflect struct index paths built once at Panel boot.
type FieldAccessor[T any] interface {
	Hydrate(record T) (map[string]any, error)
	Dehydrate(state map[string]any, target *T, allowedPaths map[string]struct{}) error
}
