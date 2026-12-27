package laravelgo

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
)

const defaultPerPage = 25

// paginate returns one page of the records in base that match spec.
func (r *rows[T]) paginate(ctx context.Context, base *model.Builder[T], spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[T], error) {
	if err := r.validateSpec(spec, aggregates); err != nil {
		return data.PageResult[T]{}, err
	}
	base = r.search(applyScope(base, r.tabScopes[spec.TabKey]), spec)
	for _, clause := range spec.Filters {
		base = applyClause(base, clause, false)
	}

	items := applyRelationLoads(base, spec)
	for _, sort := range spec.Sorts {
		direction := db.Asc
		if strings.EqualFold(sort.Direction, "desc") {
			direction = db.Desc
		}
		items = items.OrderByDirection(sort.Column, direction)
	}
	// The key makes the order of records with equal values the same on each page.
	items = items.OrderBy(r.keyColumn)

	var result data.PageResult[T]
	var err error
	page := pagination.Page{Number: max(spec.Page, 1), Size: cmp.Or(max(spec.PerPage, 0), defaultPerPage)}
	if spec.Pagination == "cursor" || spec.Cursor != "" {
		result, err = cursorPage(ctx, base, items, page, spec.Cursor)
	} else {
		result, err = numberedPage(ctx, items, page)
	}
	if err != nil {
		return data.PageResult[T]{}, fmt.Errorf("filago/data/laravelgo: paginate: %w", err)
	}
	result.Summaries, err = r.summaries(ctx, base, aggregates)
	return result, err
}

func numberedPage[T any](ctx context.Context, items *model.Builder[T], page pagination.Page) (data.PageResult[T], error) {
	paginator, err := items.Paginate(ctx, page)
	if err != nil {
		return data.PageResult[T]{}, err
	}
	return data.PageResult[T]{
		Items:   paginator.Items(),
		Total:   int64(paginator.Total()),
		Page:    paginator.CurrentPage(),
		PerPage: paginator.PerPage(),
	}, nil
}

func cursorPage[T any](ctx context.Context, base, items *model.Builder[T], page pagination.Page, cursor string) (data.PageResult[T], error) {
	if cursor != "" {
		// A cursor that is not valid, for example in an old link, gives the first page.
		if parsed, err := pagination.ParseCursor(cursor); err == nil {
			page.Cursor = parsed
		}
	}
	paginator, err := items.CursorPaginate(ctx, page)
	if err != nil {
		return data.PageResult[T]{}, err
	}
	total, err := base.Count(ctx)
	if err != nil {
		return data.PageResult[T]{}, err
	}
	result := data.PageResult[T]{Items: paginator.Items(), Total: int64(total), PerPage: paginator.PerPage()}
	if next := paginator.NextCursor(); !next.IsZero() {
		result.NextCursor = next.String()
	}
	return result, nil
}

// search limits q to the records with the search text in one of the columns.
func (r *rows[T]) search(q *model.Builder[T], spec data.QuerySpec) *model.Builder[T] {
	text := strings.TrimSpace(spec.Search)
	if text == "" {
		return q
	}
	columns := spec.SearchColumns
	if len(columns) == 0 {
		columns = r.searchColumns
	}
	if len(columns) == 0 {
		// No column can match, so the search has no results.
		return q.WhereRaw("1 = 0")
	}
	return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
		for i, column := range columns {
			g = joinClause(g, i > 0, func(sub *model.Builder[T]) *model.Builder[T] {
				return whereLike(sub, column, "%", text, "%", false)
			})
		}
		return g
	})
}

func applyRelationLoads[T any](q *model.Builder[T], spec data.QuerySpec) *model.Builder[T] {
	if len(spec.EagerLoads) > 0 {
		q = q.With(spec.EagerLoads...)
	}
	loads := make([]data.RelationAggregate, 0, len(spec.WithCounts)+len(spec.WithAggregates))
	for _, relation := range spec.WithCounts {
		loads = append(loads, data.RelationAggregate{Func: "count", Relation: relation})
	}
	loads = append(loads, spec.WithAggregates...)
	for i, load := range loads {
		if slices.Contains(loads[:i], load) {
			continue
		}
		switch load.Func {
		case "count":
			q = q.WithCount(load.Relation)
		case "exists":
			q = q.WithExists(load.Relation)
		case "sum":
			q = q.WithSum(load.Relation, load.Column)
		case "avg":
			q = q.WithAvg(load.Relation, load.Column)
		case "min":
			q = q.WithMin(load.Relation, load.Column)
		case "max":
			q = q.WithMax(load.Relation, load.Column)
		}
	}
	return q
}

// summaries calculates the aggregates of the records in q at the same time. An aggregate of
// no records has no value.
func (r *rows[T]) summaries(ctx context.Context, q *model.Builder[T], aggregates []data.AggregateRequest) (map[string]map[string]any, error) {
	if len(aggregates) == 0 {
		return nil, nil
	}
	var mu sync.Mutex
	out := make(map[string]map[string]any)
	group := task.NewGroup(ctx)
	for _, request := range aggregates {
		group.Go(func(ctx context.Context) error {
			value, err := r.aggregate(ctx, q, request)
			if err != nil || value == nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			if out[request.Column] == nil {
				out[request.Column] = make(map[string]any)
			}
			out[request.Column][request.Func] = value
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, fmt.Errorf("filago/data/laravelgo: summaries: %w", err)
	}
	return out, nil
}

func (r *rows[T]) aggregate(ctx context.Context, q *model.Builder[T], request data.AggregateRequest) (any, error) {
	switch request.Func {
	case "count":
		n, err := q.Count(ctx)
		return int64(n), err
	case "sum":
		return q.Sum[float64](ctx, request.Column)
	case "avg":
		return valueOf(q.Avg[*float64](ctx, request.Column))
	}

	// The lowest and highest values have the type of the column, for example a date.
	kind, _ := columnType(r.modelType, request.Column)
	if kind != nil && kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	switch {
	case kind == reflect.TypeFor[time.Time]():
		return extreme[time.Time](ctx, q, request)
	case kind != nil && kind.Kind() == reflect.String:
		return extreme[string](ctx, q, request)
	default:
		return extreme[float64](ctx, q, request)
	}
}

func extreme[V, T any](ctx context.Context, q *model.Builder[T], request data.AggregateRequest) (any, error) {
	if request.Func == "min" {
		return valueOf(q.Min[*V](ctx, request.Column))
	}
	return valueOf(q.Max[*V](ctx, request.Column))
}

// valueOf returns the value of ptr, or nil.
func valueOf[V any](ptr *V, err error) (any, error) {
	if ptr == nil || err != nil {
		return nil, err
	}
	return *ptr, nil
}

func (r *rows[T]) columnAllowed(column string) bool {
	_, ok := r.allowedColumns[column]
	return ok
}

// aggregateFuncs are the functions of the column summaries.
var aggregateFuncs = []string{"count", "sum", "avg", "min", "max"}

// validateSpec returns data.ErrInvalidColumn when spec names a column or relationship that the
// repository does not allow.
func (r *rows[T]) validateSpec(spec data.QuerySpec, aggregates []data.AggregateRequest) error {
	invalid := func(kind string, name any) error {
		return fmt.Errorf("%w: %s %q", data.ErrInvalidColumn, kind, name)
	}
	for _, sort := range spec.Sorts {
		if !r.columnAllowed(sort.Column) {
			return invalid("sort", sort.Column)
		}
	}
	for _, column := range spec.SearchColumns {
		if !r.columnAllowed(column) {
			return invalid("search", column)
		}
	}
	if err := r.validateClauses(spec.Filters); err != nil {
		return err
	}
	for _, request := range aggregates {
		if request.Func != "count" && !r.columnAllowed(request.Column) {
			return invalid("aggregate", request.Column)
		}
		if !slices.Contains(aggregateFuncs, request.Func) {
			return invalid("aggregate function", request.Func)
		}
	}
	for _, relation := range spec.EagerLoads {
		if !validateEagerLoadPath(r.modelType, relation) {
			return invalid("eager load", relation)
		}
	}
	for _, relation := range spec.WithCounts {
		if _, ok := r.meta.aggregates[relationAggKey{fn: "count", relation: relation}]; !ok {
			return invalid("count of relation", relation)
		}
	}
	for _, load := range spec.WithAggregates {
		if _, ok := r.meta.aggregates[relationAggKey{fn: load.Func, relation: load.Relation, column: load.Column}]; !ok {
			return invalid(load.Func+" of relation", load.Relation+"."+load.Column)
		}
	}
	return nil
}

func (r *rows[T]) validateClauses(clauses []data.FilterClause) error {
	for _, clause := range clauses {
		if len(clause.Children) > 0 {
			if err := r.validateClauses(clause.Children); err != nil {
				return err
			}
			continue
		}
		if !r.columnAllowed(clause.Key) {
			return fmt.Errorf("%w: filter %q", data.ErrInvalidColumn, clause.Key)
		}
		if err := clause.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// joinClause adds the conditions of fn to q with AND, or as a group with OR.
func joinClause[T any](q *model.Builder[T], useOr bool, fn func(*model.Builder[T]) *model.Builder[T]) *model.Builder[T] {
	if useOr {
		return q.OrWhereGroup(fn)
	}
	return fn(q)
}

func applyClause[T any](q *model.Builder[T], clause data.FilterClause, useOr bool) *model.Builder[T] {
	if len(clause.Children) == 0 {
		return joinClause(q, useOr, func(sub *model.Builder[T]) *model.Builder[T] { return whereClause(sub, clause) })
	}
	group := func(sub *model.Builder[T]) *model.Builder[T] {
		isOr := strings.EqualFold(clause.Combiner, "or")
		for i, child := range clause.Children {
			sub = applyClause(sub, child, isOr && i > 0)
		}
		return sub
	}
	if useOr {
		return q.OrWhereGroup(group)
	}
	return q.WhereGroup(group)
}

func whereClause[T any](q *model.Builder[T], clause data.FilterClause) *model.Builder[T] {
	column, value := clause.Key, clause.Value
	text := convert.Display(value)
	switch clause.Operator {
	case "", "eq":
		return q.WhereEq(column, value)
	case "neq":
		return q.WhereNe(column, value)
	case "gt":
		return q.WhereGt(column, value)
	case "gte":
		return q.WhereGe(column, value)
	case "lt":
		return q.WhereLt(column, value)
	case "lte":
		return q.WhereLe(column, value)
	case "contains":
		return whereLike(q, column, "%", text, "%", false)
	case "not_contains":
		return whereLike(q, column, "%", text, "%", true)
	case "starts_with":
		return whereLike(q, column, "", text, "%", false)
	case "ends_with":
		return whereLike(q, column, "%", text, "", false)
	case "in":
		return q.WhereIn(column, listValue(value))
	case "not_in":
		return q.WhereNotIn(column, listValue(value))
	case "null":
		return q.WhereNull(column)
	case "not_null":
		return q.WhereNotNull(column)
	case "between":
		if low, high, ok := clause.Bounds(); ok {
			return q.WhereBetween(column, low, high)
		}
	case "date_eq":
		return whereDate(q, column, "=", value)
	case "date_gt":
		return whereDate(q, column, ">", value)
	case "date_lt":
		return whereDate(q, column, "<", value)
	case "is_true":
		return q.WhereEq(column, true)
	case "is_false":
		return q.WhereEq(column, false)
	}
	// The value does not fit the operator, so no record matches.
	return q.WhereRaw("1 = 0")
}

func whereDate[T any](q *model.Builder[T], column, operator string, value any) *model.Builder[T] {
	date, ok := convert.Time(value)
	if !ok {
		return q.WhereRaw("1 = 0")
	}
	return q.WhereDate(column, operator, date.Format(time.DateOnly))
}

// listValue returns value as the argument of an IN condition.
func listValue(value any) any {
	if _, isSubquery := value.(*db.Query); isSubquery {
		return value
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.Invalid:
		return []any{}
	case reflect.Slice, reflect.Array:
		return value
	default:
		return []any{value}
	}
}

// likeEscaper escapes the LIKE wildcards with "!". A backslash is not portable as an ESCAPE
// character, because MySQL also reads it as a string escape.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// whereLike limits q to the records with text in column, whatever the case is.
func whereLike[T any](q *model.Builder[T], column, prefix, text, suffix string, negate bool) *model.Builder[T] {
	if strings.ContainsAny(text, `%_\`) && safeSQLIdentifier.MatchString(column) {
		operator := "LIKE"
		if negate {
			operator = "NOT LIKE"
		}
		return q.WhereRaw("LOWER("+column+") "+operator+" LOWER(?) ESCAPE '!'", prefix+likeEscaper.Replace(text)+suffix)
	}
	pattern := prefix + text + suffix
	if negate {
		return q.WhereNotLike(column, pattern, false)
	}
	return q.WhereLike(column, pattern, false)
}

var safeSQLIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
