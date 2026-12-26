// Package laravelgo implements Filago's data.Repository[T] backed by Official Laravel Go's
// go.laravel.com/model ORM and go.laravel.com/task concurrent summaries.
package laravelgo

import (
	"context"
	"database/sql"
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
)

// ErrNotFound re-exports data.ErrNotFound for callers importing laravelgo directly.
var ErrNotFound = data.ErrNotFound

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
	// When nil, automatically derived from database-mapped struct fields on T.
	AllowedColumns map[string]struct{}
	// SearchColumns lists columns searched when QuerySpec.Search is non-empty.
	SearchColumns []string
	// TabScopes maps ListRecords tab keys to query modifiers.
	TabScopes map[string]func(*model.Builder[T]) *model.Builder[T]
	// BaseScope applies an optional base query modifier to every read query.
	BaseScope func(*model.Builder[T]) *model.Builder[T]
}

// Repository adapts go.laravel.com/model.Query[T] to Filago's data.Repository[T]
// and data.TrashedFinder[T] contracts.
type Repository[T any] struct {
	cfg       Config[T]
	modelType reflect.Type
	keyType   reflect.Type
	meta      compiledModelMeta
}

// New constructs an immutable Laravel Go ORM Repository[T].
func New[T any](cfg Config[T]) *Repository[T] {
	if cfg.KeyColumn == "" {
		cfg.KeyColumn = "id"
	}
	if cfg.KeyOf == nil {
		keyCol := cfg.KeyColumn
		cfg.KeyOf = func(rec T) string {
			if val, ok := data.ReadPath(rec, keyCol); ok && val != nil {
				return fmt.Sprint(val)
			}
			if val, ok := data.ReadPath(rec, "id"); ok && val != nil {
				return fmt.Sprint(val)
			}
			return ""
		}
	}
	modelType := reflect.TypeFor[T]()
	if cfg.AllowedColumns == nil {
		cfg.AllowedColumns = defaultModelColumns(modelType)
	}
	keyType, _ := fieldTypeForDBColumn(modelType, cfg.KeyColumn)
	return &Repository[T]{
		cfg:       cfg,
		modelType: modelType,
		keyType:   keyType,
		meta:      compileModelMeta(modelType),
	}
}

// KeyOf returns the string primary key of record.
func (r *Repository[T]) KeyOf(record T) string {
	return r.cfg.KeyOf(record)
}

// Find loads a single record scoped to tenantID (when configured) and excluding soft-deleted rows.
func (r *Repository[T]) Find(ctx context.Context, key string, tenantID string) (T, error) {
	var zero T
	q, ok := r.keyQuery(key, tenantID, "")
	if !ok {
		return zero, data.ErrNotFound
	}
	rec, err := q.First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return zero, data.ErrNotFound
		}
		return rec, fmt.Errorf("filago/data/laravelgo: find %s: %w", key, err)
	}
	return rec, nil
}

// FindTrashed loads a single record scoped to tenantID (when configured) regardless of
// soft-delete state, reporting whether the record is currently trashed.
func (r *Repository[T]) FindTrashed(ctx context.Context, key string, tenantID string) (T, bool, error) {
	var zero T
	q, ok := r.keyQuery(key, tenantID, "with")
	if !ok {
		return zero, false, data.ErrNotFound
	}
	rec, err := q.First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return zero, false, data.ErrNotFound
		}
		return rec, false, fmt.Errorf("filago/data/laravelgo: find trashed %s: %w", key, err)
	}
	return rec, r.IsTrashed(rec), nil
}

// IsTrashed reports whether record is soft-deleted based on SoftDeleteColumn.
func (r *Repository[T]) IsTrashed(record T) bool {
	if r.cfg.SoftDeleteColumn == "" {
		return false
	}
	return isSoftDeleted(record, r.cfg.SoftDeleteColumn)
}

// Paginate executes a server-validated query with optional relation counts/aggregates
// and concurrent column summaries via go.laravel.com/task.
func (r *Repository[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[T], error) {
	if err := validateQuerySpec(r.cfg.AllowedColumns, r.modelType, r.meta, spec, aggregates); err != nil {
		return data.PageResult[T]{}, err
	}
	base := r.baseQuery(spec.TenantID, spec.Trashed)
	return executePaginate(ctx, base, spec, aggregates, r.cfg.KeyColumn, r.cfg.SearchColumns, r.cfg.TabScopes)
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

func (r *Repository[T]) verifyTenant(ctx context.Context, record T) error {
	if r.cfg.TenantColumn == "" {
		return nil
	}
	tenant, ok := data.ReadPath(record, r.cfg.TenantColumn)
	if !ok || tenant == nil || reflect.ValueOf(tenant).IsZero() {
		// The caller works without a tenant, so there is no scope to check.
		return nil
	}
	key := r.KeyOf(record)
	parsedKey, ok := parseModelKey(r.keyType, key)
	if !ok {
		return data.ErrNotFound
	}
	owned, err := model.Query[T]().
		WhereEq(r.cfg.KeyColumn, parsedKey).
		WhereEq(r.cfg.TenantColumn, tenant).
		Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify tenant of %s: %w", key, err)
	}
	if !owned {
		return data.ErrNotFound
	}
	return nil
}

// Delete soft-deletes (when SoftDeleteColumn is configured) or permanently deletes the record.
func (r *Repository[T]) Delete(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn == "" {
		return r.ForceDelete(ctx, key, tenantID)
	}
	return r.writeKey("soft delete", key, tenantID, "", func(q *model.Builder[T]) (int64, error) {
		return q.Update(ctx, db.Values{r.cfg.SoftDeleteColumn: date.Now(ctx)})
	})
}

// Restore clears SoftDeleteColumn on a trashed record.
func (r *Repository[T]) Restore(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn == "" {
		return nil
	}
	return r.writeKey("restore", key, tenantID, "only", func(q *model.Builder[T]) (int64, error) {
		return q.Update(ctx, db.Values{r.cfg.SoftDeleteColumn: nil})
	})
}

// ForceDelete permanently removes a record matching key and tenantID.
func (r *Repository[T]) ForceDelete(ctx context.Context, key string, tenantID string) error {
	return r.writeKey("force delete", key, tenantID, "with", func(q *model.Builder[T]) (int64, error) {
		return q.Delete(ctx)
	})
}

// writeKey runs write against the single record that matches key and tenantID, and
// returns data.ErrNotFound when no row changes.
func (r *Repository[T]) writeKey(
	verb, key, tenantID, trashed string,
	write func(*model.Builder[T]) (int64, error),
) error {
	q, ok := r.keyQuery(key, tenantID, trashed)
	if !ok {
		return data.ErrNotFound
	}
	affected, err := write(q)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: %s %s: %w", verb, key, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

// Reorder updates column in a single transaction to 1-based positions matching orderedKeys.
func (r *Repository[T]) Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error {
	if !columnAllowed(r.cfg.AllowedColumns, column) {
		return fmt.Errorf("%w: reorder %q", data.ErrInvalidColumn, column)
	}
	return db.Transaction(ctx, func(txCtx context.Context) error {
		for idx, key := range orderedKeys {
			q, ok := r.keyQuery(key, tenantID, "")
			if !ok {
				continue
			}
			if _, err := q.Update(txCtx, db.Values{column: idx + 1}); err != nil {
				return fmt.Errorf("filago/data/laravelgo: reorder %s: %w", key, err)
			}
		}
		return nil
	})
}

// keyQuery returns baseQuery limited to key. The result is false when key cannot be a
// value of the primary key type.
func (r *Repository[T]) keyQuery(key, tenantID, trashed string) (*model.Builder[T], bool) {
	parsedKey, ok := parseModelKey(r.keyType, key)
	if !ok {
		return nil, false
	}
	return r.baseQuery(tenantID, trashed).WhereEq(r.cfg.KeyColumn, parsedKey), true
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

func executePaginate[T any](
	ctx context.Context,
	base *model.Builder[T],
	spec data.QuerySpec,
	aggregates []data.AggregateRequest,
	keyColumn string,
	defaultSearchCols []string,
	tabScopes map[string]func(*model.Builder[T]) *model.Builder[T],
) (data.PageResult[T], error) {
	if spec.TabKey != "" && tabScopes != nil {
		if fn, ok := tabScopes[spec.TabKey]; ok && fn != nil {
			base = fn(base)
		}
	}

	if q := strings.TrimSpace(spec.Search); q != "" {
		cols := spec.SearchColumns
		if len(cols) == 0 {
			cols = defaultSearchCols
		}
		if len(cols) > 0 {
			base = base.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
				for i, col := range cols {
					g = applyLikeClause(g, col, "%", q, "%", false, i > 0)
				}
				return g
			})
		}
	}

	base = applyFilters(base, spec.Filters)

	queryForItems := applyRelationLoads(base, spec)

	for _, s := range spec.Sorts {
		dir := db.Asc
		if strings.EqualFold(s.Direction, "desc") {
			dir = db.Desc
		}
		queryForItems = queryForItems.OrderByDirection(s.Column, dir)
	}
	// Deterministic tie-breaker per Laravel Go pagination best practices.
	queryForItems = queryForItems.OrderBy(keyColumn)

	perPage := spec.PerPage
	if perPage <= 0 {
		perPage = 25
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
		summaries, err := computeModelAggregates(ctx, base, aggregates)
		if err != nil {
			return data.PageResult[T]{}, err
		}
		total, err := base.Count(ctx)
		if err != nil {
			return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: count: %w", err)
		}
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

	paginator, err := queryForItems.Paginate(ctx, pagination.Page{
		Number: max(spec.Page, 1),
		Size:   perPage,
	})
	if err != nil {
		return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: paginate: %w", err)
	}

	summaries, err := computeModelAggregates(ctx, base, aggregates)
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

func applyRelationLoads[T any](q *model.Builder[T], spec data.QuerySpec) *model.Builder[T] {
	if len(spec.EagerLoads) > 0 {
		q = q.With(spec.EagerLoads...)
	}

	seen := make(map[relationAggKey]struct{}, len(spec.WithCounts)+len(spec.WithAggregates))
	for _, rel := range spec.WithCounts {
		k := relationAggKey{fn: "count", relation: rel}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		q = q.WithCount(rel)
	}
	for _, agg := range spec.WithAggregates {
		fn := strings.ToLower(strings.TrimSpace(agg.Func))
		k := relationAggKey{fn: fn, relation: agg.Relation, column: agg.Column}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		switch fn {
		case "count":
			q = q.WithCount(agg.Relation)
		case "exists":
			q = q.WithExists(agg.Relation)
		case "sum":
			q = q.WithSum(agg.Relation, agg.Column)
		case "avg":
			q = q.WithAvg(agg.Relation, agg.Column)
		case "min":
			q = q.WithMin(agg.Relation, agg.Column)
		case "max":
			q = q.WithMax(agg.Relation, agg.Column)
		}
	}
	return q
}

func computeModelAggregates[T any](ctx context.Context, base *model.Builder[T], aggregates []data.AggregateRequest) (map[string]map[string]any, error) {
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

	g := task.NewGroup(ctx)
	for _, a := range aggregates {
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

func columnAllowed(allowed map[string]struct{}, col string) bool {
	if len(allowed) == 0 {
		return false
	}
	_, ok := allowed[col]
	return ok
}

func isSafeSQLIdentifier(col string) bool {
	if col == "" {
		return false
	}
	for i := 0; i < len(col); i++ {
		ch := col[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || (i > 0 && ((ch >= '0' && ch <= '9') || ch == '.')) {
			continue
		}
		return false
	}
	return true
}

// escapeLikeLiteral escapes LIKE wildcards with "!". A backslash is not portable as an
// ESCAPE character, because MySQL also reads it as a string escape.
func escapeLikeLiteral(s string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s)
}

func applyLikeClause[T any](q *model.Builder[T], col, prefix, raw, suffix string, negate, useOr bool) *model.Builder[T] {
	if !strings.ContainsAny(raw, `%_\`) {
		pattern := prefix + raw + suffix
		if negate {
			if useOr {
				return q.OrWhereGroup(func(sub *model.Builder[T]) *model.Builder[T] {
					return sub.WhereNotLike(col, pattern, false)
				})
			}
			return q.WhereNotLike(col, pattern, false)
		}
		if useOr {
			return q.OrWhereLike(col, pattern, false)
		}
		return q.WhereLike(col, pattern, false)
	}
	if !isSafeSQLIdentifier(col) {
		return q
	}
	pattern := prefix + escapeLikeLiteral(raw) + suffix
	expr := "LOWER(" + col + ") LIKE LOWER(?) ESCAPE '!'"
	if negate {
		expr = "LOWER(" + col + ") NOT LIKE LOWER(?) ESCAPE '!'"
	}
	if useOr {
		return q.OrWhereRaw(expr, pattern)
	}
	return q.WhereRaw(expr, pattern)
}

func validateQuerySpec(
	allowed map[string]struct{},
	modelType reflect.Type,
	meta compiledModelMeta,
	spec data.QuerySpec,
	aggregates []data.AggregateRequest,
) error {
	for _, s := range spec.Sorts {
		if !columnAllowed(allowed, s.Column) {
			return fmt.Errorf("%w: sort %q", data.ErrInvalidColumn, s.Column)
		}
	}
	for _, col := range spec.SearchColumns {
		if !columnAllowed(allowed, col) {
			return fmt.Errorf("%w: search %q", data.ErrInvalidColumn, col)
		}
	}
	if err := validateFilterClauses(allowed, spec.Filters); err != nil {
		return err
	}
	for _, a := range aggregates {
		if a.Column != "" && !columnAllowed(allowed, a.Column) {
			return fmt.Errorf("%w: aggregate %q", data.ErrInvalidColumn, a.Column)
		}
	}
	for _, rel := range spec.EagerLoads {
		if !validateEagerLoadPath(modelType, rel) {
			return fmt.Errorf("%w: eager load %q", data.ErrInvalidColumn, rel)
		}
	}
	for _, rel := range spec.WithCounts {
		if _, ok := meta.aggregates[relationAggKey{fn: "count", relation: rel}]; !ok {
			return fmt.Errorf("%w: with_count %q", data.ErrInvalidColumn, rel)
		}
	}
	for _, agg := range spec.WithAggregates {
		fn := strings.ToLower(strings.TrimSpace(agg.Func))
		k := relationAggKey{fn: fn, relation: agg.Relation, column: agg.Column}
		if _, ok := meta.aggregates[k]; !ok {
			return fmt.Errorf("%w: relation aggregate %s(%s.%s)", data.ErrInvalidColumn, agg.Func, agg.Relation, agg.Column)
		}
	}
	return nil
}

func validateFilterClauses(allowed map[string]struct{}, clauses []data.FilterClause) error {
	for _, c := range clauses {
		if len(c.Children) > 0 {
			if err := validateFilterClauses(allowed, c.Children); err != nil {
				return err
			}
			continue
		}
		if c.Key == "" || !columnAllowed(allowed, c.Key) {
			return fmt.Errorf("%w: filter %q", data.ErrInvalidColumn, c.Key)
		}
		op := strings.ToLower(strings.TrimSpace(c.Operator))
		if op == "" {
			op = "eq"
		}
		switch op {
		case "eq", "neq", "gt", "gte", "lt", "lte",
			"contains", "not_contains", "starts_with", "ends_with",
			"in", "not_in", "null", "not_null",
			"date_eq", "date_gt", "date_lt", "is_true", "is_false":
		case "between":
			rv := reflect.ValueOf(c.Value)
			if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) || rv.Len() != 2 {
				return fmt.Errorf("%w: between filter %q requires 2 bounds", data.ErrInvalidColumn, c.Key)
			}
		default:
			return fmt.Errorf("%w: unsupported filter operator %q", data.ErrInvalidColumn, c.Operator)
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

	applyGrouped := func(fn func(*model.Builder[T]) *model.Builder[T]) *model.Builder[T] {
		if useOr {
			return q.OrWhereGroup(fn)
		}
		return fn(q)
	}

	op := strings.ToLower(strings.TrimSpace(c.Operator))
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
		return applyLikeClause(q, c.Key, "%", fmt.Sprint(c.Value), "%", false, useOr)
	case "not_contains":
		return applyLikeClause(q, c.Key, "%", fmt.Sprint(c.Value), "%", true, useOr)
	case "starts_with":
		return applyLikeClause(q, c.Key, "", fmt.Sprint(c.Value), "%", false, useOr)
	case "ends_with":
		return applyLikeClause(q, c.Key, "%", fmt.Sprint(c.Value), "", false, useOr)
	case "in":
		vals := normalizeSliceArg(c.Value)
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereIn(c.Key, vals)
		})
	case "not_in":
		vals := normalizeSliceArg(c.Value)
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereNotIn(c.Key, vals)
		})
	case "null":
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereNull(c.Key)
		})
	case "not_null":
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereNotNull(c.Key)
		})
	case "between":
		rv := reflect.ValueOf(c.Value)
		if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() == 2 {
			low, high := rv.Index(0).Interface(), rv.Index(1).Interface()
			return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
				return sub.WhereBetween(c.Key, low, high)
			})
		}
	case "date_eq":
		val := normalizeDateValue(c.Value)
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereDate(c.Key, "=", val)
		})
	case "date_gt":
		val := normalizeDateValue(c.Value)
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereDate(c.Key, ">", val)
		})
	case "date_lt":
		val := normalizeDateValue(c.Value)
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereDate(c.Key, "<", val)
		})
	case "is_true":
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereEq(c.Key, true)
		})
	case "is_false":
		return applyGrouped(func(sub *model.Builder[T]) *model.Builder[T] {
			return sub.WhereEq(c.Key, false)
		})
	}
	return q
}

func normalizeSliceArg(v any) any {
	if v == nil {
		return []any{}
	}
	if _, isSub := v.(*db.Query); isSub {
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		return v
	}
	return []any{v}
}

func normalizeDateValue(v any) any {
	if t, ok := convert.Time(v); ok {
		return t.Format(time.DateOnly)
	}
	switch val := v.(type) {
	case *time.Time:
		return nil
	case string:
		return strings.TrimSpace(val)
	default:
		return v
	}
}

func isSoftDeleted(record any, col string) bool {
	val, exists := data.ReadPath(record, col)
	if !exists || val == nil {
		return false
	}
	switch v := val.(type) {
	case time.Time:
		return !v.IsZero()
	case *time.Time:
		return v != nil && !v.IsZero()
	case sql.NullTime:
		return v.Valid && !v.Time.IsZero()
	}
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return !rv.IsNil()
	}
	return !rv.IsZero()
}

// -----------------------------------------------------------------------------
// Boot-compiled go.laravel.com/model struct metadata (immutable after New)
// -----------------------------------------------------------------------------

type relationAggKey struct {
	fn       string
	relation string
	column   string
}

type relationTagInfo struct {
	name       string
	kind       string
	related    reflect.Type
	foreignKey string
	morph      string
}

type compiledModelMeta struct {
	relations  map[string]relationTagInfo
	aggregates map[relationAggKey]struct{}
}

func unwrapElementModelType(t reflect.Type) reflect.Type {
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return t
	}
	hasJoin := false
	var embedded reflect.Type
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Tag.Get("model") == "join" && f.Type.Kind() == reflect.Struct {
			hasJoin = true
		} else if f.Anonymous && f.Type.Kind() == reflect.Struct && f.IsExported() {
			embedded = f.Type
		}
	}
	if hasJoin && embedded != nil {
		return embedded
	}
	return t
}

func defaultModelColumns(t reflect.Type) map[string]struct{} {
	cols := make(map[string]struct{})
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return cols
	}
	for _, f := range db.Fields(t) {
		cols[f.Column] = struct{}{}
	}
	return cols
}

func hasDBColumn(t reflect.Type, col string) bool {
	_, ok := fieldTypeForDBColumn(t, col)
	return ok
}

func fieldTypeForDBColumn(t reflect.Type, col string) (reflect.Type, bool) {
	if col == "" {
		return nil, false
	}
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return nil, false
	}
	for _, f := range db.Fields(t) {
		if f.Column == col {
			return t.FieldByIndex(f.Index).Type, true
		}
	}
	return nil, false
}

func parseModelKey(t reflect.Type, key string) (any, bool) {
	if t == nil {
		return key, true
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	ptr := reflect.New(t)
	if text, ok := ptr.Interface().(encoding.TextUnmarshaler); ok {
		if err := text.UnmarshalText([]byte(key)); err != nil {
			return nil, false
		}
		return ptr.Elem().Interface(), true
	}
	v := ptr.Elem()
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(key, 10, t.Bits())
		if err != nil {
			return nil, false
		}
		v.SetInt(n)
		return v.Interface(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(key, 10, t.Bits())
		if err != nil {
			return nil, false
		}
		v.SetUint(n)
		return v.Interface(), true
	case reflect.String:
		v.SetString(key)
		return v.Interface(), true
	default:
		return key, true
	}
}

func compileModelMeta(t reflect.Type) compiledModelMeta {
	meta := compiledModelMeta{
		relations:  make(map[string]relationTagInfo),
		aggregates: make(map[relationAggKey]struct{}),
	}
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return meta
	}

	type pendingAgg struct {
		fn       string
		relation string
		column   string
		field    reflect.StructField
	}
	var pending []pendingAgg

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup("model")
		if !ok {
			continue
		}
		kind, opts, _ := strings.Cut(tag, ",")
		if kind == "count" {
			pending = append(pending, pendingAgg{fn: "count", field: f})
			continue
		}
		if fn, target, hasEq := strings.Cut(kind, "="); hasEq && fn != "count" && isRelationAggFunc(fn) {
			rel, col, _ := strings.Cut(target, ".")
			pending = append(pending, pendingAgg{fn: fn, relation: rel, column: col, field: f})
			continue
		}
		if !isModelRelationKind(kind) {
			continue
		}

		info := relationTagInfo{
			name: db.ColumnName(f.Name),
			kind: kind,
		}
		switch kind {
		case "morph_to":
			info.related = f.Type
		case "belongs_to", "has_one", "morph_one", "has_one_through":
			if f.Type.Kind() == reflect.Pointer {
				info.related = f.Type.Elem()
			}
		default:
			if f.Type.Kind() == reflect.Slice {
				info.related = f.Type.Elem()
			}
		}
		for _, opt := range strings.Split(opts, ",") {
			if opt == "" {
				continue
			}
			k, v, _ := strings.Cut(opt, "=")
			switch k {
			case "foreign_key":
				info.foreignKey = v
			case "name":
				info.morph = v
			}
		}
		meta.relations[info.name] = info
	}

	for _, p := range pending {
		relName := p.relation
		if p.fn == "count" {
			var ok bool
			relName, ok = strings.CutSuffix(db.ColumnName(p.field.Name), "_count")
			if !ok {
				continue
			}
		}
		relInfo, ok := meta.relations[relName]
		if !ok || relInfo.kind == "morph_to" {
			continue
		}
		if p.fn == "count" || p.fn == "exists" {
			if p.column != "" {
				continue
			}
			meta.aggregates[relationAggKey{fn: p.fn, relation: relName}] = struct{}{}
			continue
		}
		if p.column == "" || !hasDBColumn(relInfo.related, p.column) {
			continue
		}
		meta.aggregates[relationAggKey{fn: p.fn, relation: relName, column: p.column}] = struct{}{}
	}

	return meta
}

func validateEagerLoadPath(rootType reflect.Type, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	currType := rootType
	segments := strings.Split(path, ".")
	for i, seg := range segments {
		if seg == "" {
			return false
		}
		m := compileModelMeta(currType)
		rel, ok := m.relations[seg]
		if !ok {
			return false
		}
		if rel.kind == "morph_to" {
			return i == len(segments)-1
		}
		if rel.related == nil {
			return false
		}
		currType = rel.related
	}
	return true
}

func isRelationAggFunc(fn string) bool {
	switch fn {
	case "count", "sum", "avg", "min", "max", "exists":
		return true
	default:
		return false
	}
}

func isModelRelationKind(kind string) bool {
	switch kind {
	case "belongs_to", "has_one", "has_many", "belongs_to_many",
		"morph_to", "morph_one", "morph_many",
		"morph_to_many", "morphed_by_many",
		"has_one_through", "has_many_through":
		return true
	default:
		return false
	}
}
