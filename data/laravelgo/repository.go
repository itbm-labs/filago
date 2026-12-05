// Package laravelgo implements Filago's data.Repository[T] backed by Official Laravel Go's
// go.laravel.com/model ORM and go.laravel.com/task concurrent summaries.
package laravelgo

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/data"
)

// Config configures a Laravel Go model-backed data.Repository[T].
type Config[T any] struct {
	// KeyOf extracts the string primary key from a model value. Defaults to reading ID.
	KeyOf func(T) string
	// KeyColumn is the SQL primary key column (default "id").
	KeyColumn string
	// TenantColumn enables automatic multi-tenant WHERE scoping (e.g. "tenant_id").
	TenantColumn string
	// SoftDeleteColumn enables soft deletes via a nullable timestamp column (e.g. "deleted_at").
	SoftDeleteColumn string
	// AllowedColumns strictly allow-lists client-accessible sort, filter, search, and aggregate columns.
	// When nil, automatically derived from exported struct fields on T.
	AllowedColumns map[string]struct{}
	// SearchColumns lists columns searched when QuerySpec.Search is non-empty.
	SearchColumns []string
	// TabScopes maps ListRecords tab keys to query modifiers.
	TabScopes map[string]func(*model.Builder[T]) *model.Builder[T]
	// BaseScope applies an optional base query modifier to every read query.
	BaseScope func(*model.Builder[T]) *model.Builder[T]
}

// Repository adapts go.laravel.com/model.Query[T] to Filago's data.Repository[T] contract.
type Repository[T any] struct {
	cfg Config[T]
}

// New constructs an immutable Laravel Go ORM Repository[T].
func New[T any](cfg Config[T]) *Repository[T] {
	if cfg.KeyColumn == "" {
		cfg.KeyColumn = "id"
	}
	if cfg.KeyOf == nil {
		cfg.KeyOf = func(rec T) string {
			if val, ok := data.ReadPath(rec, cfg.KeyColumn); ok && val != nil {
				return fmt.Sprint(val)
			}
			if val, ok := data.ReadPath(rec, "id"); ok && val != nil {
				return fmt.Sprint(val)
			}
			return ""
		}
	}
	if cfg.AllowedColumns == nil {
		cfg.AllowedColumns = data.StructColumns[T]()
	}
	return &Repository[T]{cfg: cfg}
}

// KeyOf returns the string primary key of record.
func (r *Repository[T]) KeyOf(record T) string {
	return r.cfg.KeyOf(record)
}

// Find loads a single record scoped to tenantID (when configured) and excluding soft-deleted rows.
func (r *Repository[T]) Find(ctx context.Context, key string, tenantID string) (T, error) {
	q := r.baseQuery(tenantID, "")
	rec, err := q.WhereEq(r.cfg.KeyColumn, key).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			var zero T
			return zero, data.ErrNotFound
		}
		return rec, fmt.Errorf("filago/data/laravelgo: find %s: %w", key, err)
	}
	return rec, nil
}

// Paginate executes a server-validated query with optional concurrent summaries via go.laravel.com/task.
func (r *Repository[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[T], error) {
	if err := r.validateSpec(spec, aggregates); err != nil {
		return data.PageResult[T]{}, err
	}

	base := r.baseQuery(spec.TenantID, spec.Trashed)
	if spec.TabKey != "" && r.cfg.TabScopes != nil {
		if fn, ok := r.cfg.TabScopes[spec.TabKey]; ok && fn != nil {
			base = fn(base)
		}
	}

	if q := strings.TrimSpace(spec.Search); q != "" {
		cols := spec.SearchColumns
		if len(cols) == 0 {
			cols = r.cfg.SearchColumns
		}
		if len(cols) > 0 {
			pattern := "%" + q + "%"
			base = base.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
				for i, col := range cols {
					if i == 0 {
						g = g.WhereLike(col, pattern, false)
					} else {
						g = g.OrWhereLike(col, pattern, false)
					}
				}
				return g
			})
		}
	}

	base = applyFilters(base, spec.Filters)

	queryForItems := base
	if len(spec.EagerLoads) > 0 {
		queryForItems = queryForItems.With(spec.EagerLoads...)
	}

	if len(spec.Sorts) > 0 {
		for _, s := range spec.Sorts {
			dir := db.Asc
			if strings.EqualFold(s.Direction, "desc") {
				dir = db.Desc
			}
			queryForItems = queryForItems.OrderByDirection(s.Column, dir)
		}
		// Deterministic tie-breaker per Laravel Go pagination best practices.
		queryForItems = queryForItems.OrderBy(r.cfg.KeyColumn)
	} else {
		queryForItems = queryForItems.OrderBy(r.cfg.KeyColumn)
	}

	perPage := spec.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	pageNum := spec.Page
	if pageNum <= 0 {
		pageNum = 1
	}

	pageSpec := pagination.Page{
		Number: pageNum,
		Size:   perPage,
	}

	if spec.Pagination == "cursor" || spec.Cursor != "" {
		var cursor pagination.Cursor
		if spec.Cursor != "" {
			parsed, err := pagination.ParseCursor(spec.Cursor)
			if err != nil {
				return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: invalid cursor: %w", err)
			}
			cursor = parsed
		}
		paginator, err := queryForItems.CursorPaginate(ctx, pagination.Page{
			Size:   perPage,
			Cursor: cursor,
		})
		if err != nil {
			return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: cursor paginate: %w", err)
		}
		summaries, err := r.computeAggregates(ctx, base, aggregates)
		if err != nil {
			return data.PageResult[T]{}, err
		}
		total, _ := base.Count(ctx)
		next := ""
		if n := paginator.NextCursor(); !n.IsZero() {
			next = n.String()
		}
		return data.PageResult[T]{
			Items:      paginator.Items(),
			Total:      int64(total),
			PerPage:    paginator.PerPage(),
			NextCursor: next,
			Summaries:  summaries,
		}, nil
	}

	paginator, err := queryForItems.Paginate(ctx, pageSpec)
	if err != nil {
		return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: paginate: %w", err)
	}

	summaries, err := r.computeAggregates(ctx, base, aggregates)
	if err != nil {
		return data.PageResult[T]{}, err
	}

	return data.PageResult[T]{
		Items:     paginator.Items(),
		Total:     int64(paginator.Total()),
		Page:      paginator.CurrentPage(),
		PerPage:   paginator.PerPage(),
		Summaries: summaries,
	}, nil
}

// Create inserts a new model record via model.Create.
func (r *Repository[T]) Create(ctx context.Context, record *T) error {
	if err := model.Create(ctx, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: create: %w", err)
	}
	return nil
}

// Update saves changes to an existing model record via model.Save.
func (r *Repository[T]) Update(ctx context.Context, record *T) error {
	if err := model.Save(ctx, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: update: %w", err)
	}
	return nil
}

// Delete soft-deletes (when SoftDeleteColumn is configured) or permanently deletes the record.
func (r *Repository[T]) Delete(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn != "" {
		q := r.baseQuery(tenantID, "")
		now := date.Now(ctx)
		affected, err := q.WhereEq(r.cfg.KeyColumn, key).Update(ctx, db.Values{
			r.cfg.SoftDeleteColumn: now,
		})
		if err != nil {
			return fmt.Errorf("filago/data/laravelgo: soft delete %s: %w", key, err)
		}
		if affected == 0 {
			return data.ErrNotFound
		}
		return nil
	}
	return r.ForceDelete(ctx, key, tenantID)
}

// Restore clears SoftDeleteColumn on a trashed record.
func (r *Repository[T]) Restore(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn == "" {
		return nil
	}
	q := r.baseQuery(tenantID, "only")
	affected, err := q.WhereEq(r.cfg.KeyColumn, key).Update(ctx, db.Values{
		r.cfg.SoftDeleteColumn: nil,
	})
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: restore %s: %w", key, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

// ForceDelete permanently removes a record matching key and tenantID.
func (r *Repository[T]) ForceDelete(ctx context.Context, key string, tenantID string) error {
	q := r.baseQuery(tenantID, "with")
	affected, err := q.WhereEq(r.cfg.KeyColumn, key).Delete(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: force delete %s: %w", key, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

// Reorder updates column in a single transaction to 1-based positions matching orderedKeys.
func (r *Repository[T]) Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error {
	if !r.columnAllowed(column) {
		return fmt.Errorf("%w: reorder %q", data.ErrInvalidColumn, column)
	}
	return db.Transaction(ctx, func(txCtx context.Context) error {
		for idx, key := range orderedKeys {
			q := r.baseQuery(tenantID, "")
			if _, err := q.WhereEq(r.cfg.KeyColumn, key).Update(txCtx, db.Values{
				column: idx + 1,
			}); err != nil {
				return fmt.Errorf("filago/data/laravelgo: reorder %s: %w", key, err)
			}
		}
		return nil
	})
}

func (r *Repository[T]) baseQuery(tenantID string, trashed string) *model.Builder[T] {
	q := model.Query[T]()
	if r.cfg.BaseScope != nil {
		q = r.cfg.BaseScope(q)
	}
	if r.cfg.TenantColumn != "" && tenantID != "" {
		q = q.WhereEq(r.cfg.TenantColumn, tenantID)
	}
	if r.cfg.SoftDeleteColumn != "" {
		switch trashed {
		case "with":
			// Include active and trashed rows.
		case "only":
			q = q.WhereNotNull(r.cfg.SoftDeleteColumn)
		default:
			q = q.WhereNull(r.cfg.SoftDeleteColumn)
		}
	}
	return q
}

func (r *Repository[T]) computeAggregates(ctx context.Context, base *model.Builder[T], aggregates []data.AggregateRequest) (map[string]map[string]any, error) {
	if len(aggregates) == 0 {
		return nil, nil
	}

	var mu sync.Mutex
	out := make(map[string]map[string]any)
	setResult := func(col, fn string, val any) {
		mu.Lock()
		defer mu.Unlock()
		if out[col] == nil {
			out[col] = make(map[string]any)
		}
		out[col][fn] = val
	}

	// Execute aggregates concurrently via go.laravel.com/task when outside a single-connection SQLite tx,
	// or run safely through task.NewGroup (Go's sql.DB pool serializes on single-conn SQLite automatically).
	g := task.NewGroup(ctx)
	for _, agg := range aggregates {
		a := agg
		g.Go(func(tctx context.Context) error {
			fn := strings.ToLower(a.Func)
			switch fn {
			case "count":
				n, err := base.Count(tctx)
				if err != nil {
					return err
				}
				setResult(a.Column, fn, int64(n))
			case "sum":
				v, err := base.Sum[*float64](tctx, a.Column)
				if err != nil {
					return err
				}
				if v != nil {
					setResult(a.Column, fn, *v)
				} else {
					setResult(a.Column, fn, 0.0)
				}
			case "avg":
				v, err := base.Avg[*float64](tctx, a.Column)
				if err != nil {
					return err
				}
				if v != nil {
					setResult(a.Column, fn, *v)
				} else {
					setResult(a.Column, fn, 0.0)
				}
			case "min":
				v, err := base.Min[*float64](tctx, a.Column)
				if err != nil {
					return err
				}
				if v != nil {
					setResult(a.Column, fn, *v)
				}
			case "max":
				v, err := base.Max[*float64](tctx, a.Column)
				if err != nil {
					return err
				}
				if v != nil {
					setResult(a.Column, fn, *v)
				}
			default:
				return fmt.Errorf("filago/data/laravelgo: unsupported aggregate %q", a.Func)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, fmt.Errorf("filago/data/laravelgo: summaries: %w", err)
	}
	return out, nil
}

func (r *Repository[T]) columnAllowed(col string) bool {
	if len(r.cfg.AllowedColumns) == 0 {
		return true
	}
	_, ok := r.cfg.AllowedColumns[col]
	return ok
}

func (r *Repository[T]) validateSpec(spec data.QuerySpec, aggregates []data.AggregateRequest) error {
	for _, s := range spec.Sorts {
		if !r.columnAllowed(s.Column) {
			return fmt.Errorf("%w: sort %q", data.ErrInvalidColumn, s.Column)
		}
	}
	for _, col := range spec.SearchColumns {
		if !r.columnAllowed(col) {
			return fmt.Errorf("%w: search %q", data.ErrInvalidColumn, col)
		}
	}
	if err := r.validateFilters(spec.Filters); err != nil {
		return err
	}
	for _, a := range aggregates {
		if a.Column != "" && !r.columnAllowed(a.Column) {
			return fmt.Errorf("%w: aggregate %q", data.ErrInvalidColumn, a.Column)
		}
	}
	return nil
}

func (r *Repository[T]) validateFilters(clauses []data.FilterClause) error {
	for _, c := range clauses {
		if c.Key != "" && !r.columnAllowed(c.Key) {
			return fmt.Errorf("%w: filter %q", data.ErrInvalidColumn, c.Key)
		}
		if len(c.Children) > 0 {
			if err := r.validateFilters(c.Children); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyFilters[T any](q *model.Builder[T], clauses []data.FilterClause) *model.Builder[T] {
	for _, c := range clauses {
		q = applyClause(q, c, false)
	}
	return q
}

func applyClause[T any](q *model.Builder[T], c data.FilterClause, useOr bool) *model.Builder[T] {
	if len(c.Children) > 0 {
		fn := func(sub *model.Builder[T]) *model.Builder[T] {
			isOr := strings.EqualFold(c.Combiner, "or")
			for i, child := range c.Children {
				sub = applyClause(sub, child, isOr && i > 0)
			}
			return sub
		}
		if useOr {
			return q.OrWhereGroup(fn)
		}
		return q.WhereGroup(fn)
	}

	op := strings.ToLower(c.Operator)
	if op == "" {
		op = "eq"
	}
	switch op {
	case "eq":
		if useOr {
			return q.OrWhereEq(c.Key, c.Value)
		}
		return q.WhereEq(c.Key, c.Value)
	case "neq":
		if useOr {
			return q.OrWhereNe(c.Key, c.Value)
		}
		return q.WhereNe(c.Key, c.Value)
	case "gt":
		if useOr {
			return q.OrWhereGt(c.Key, c.Value)
		}
		return q.WhereGt(c.Key, c.Value)
	case "gte":
		if useOr {
			return q.OrWhereGe(c.Key, c.Value)
		}
		return q.WhereGe(c.Key, c.Value)
	case "lt":
		if useOr {
			return q.OrWhereLt(c.Key, c.Value)
		}
		return q.WhereLt(c.Key, c.Value)
	case "lte":
		if useOr {
			return q.OrWhereLe(c.Key, c.Value)
		}
		return q.WhereLe(c.Key, c.Value)
	case "contains":
		pattern := "%" + fmt.Sprint(c.Value) + "%"
		if useOr {
			return q.OrWhereLike(c.Key, pattern, false)
		}
		return q.WhereLike(c.Key, pattern, false)
	case "in":
		return q.WhereIn(c.Key, c.Value)
	case "null":
		return q.WhereNull(c.Key)
	case "not_null":
		return q.WhereNotNull(c.Key)
	case "between":
		rv := reflect.ValueOf(c.Value)
		if rv.Kind() == reflect.Slice && rv.Len() == 2 {
			return q.WhereBetween(c.Key, rv.Index(0).Interface(), rv.Index(1).Interface())
		}
	}
	return q
}

// ErrNotFound re-exports data.ErrNotFound for callers importing laravelgo directly.
var ErrNotFound = errors.New("filago/data/laravelgo: record not found")
