package laravelgo

import (
	"cmp"
	"context"
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
)

// rows has the settings and the queries that a Repository and a RelatedRepository have in
// common. It is immutable.
type rows[T any] struct {
	keyOf            func(T) string
	keyColumn        string
	tenantColumn     string
	softDeleteColumn string
	allowedColumns   map[string]struct{}
	searchColumns    []string
	tabScopes        map[string]func(*model.Builder[T]) *model.Builder[T]
	baseScope        func(*model.Builder[T]) *model.Builder[T]

	modelType reflect.Type
	keyType   reflect.Type
	meta      compiledModelMeta
}

// newRows sets the defaults and the model metadata of rows.
func newRows[T any](r rows[T]) rows[T] {
	r.modelType = reflect.TypeFor[T]()
	r.meta = modelMeta(r.modelType)
	r.keyColumn = cmp.Or(r.keyColumn, "id")
	r.keyType, _ = columnType(r.modelType, r.keyColumn)
	if r.allowedColumns == nil {
		r.allowedColumns = modelColumns(r.modelType)
	}
	if r.keyOf == nil {
		column := r.keyColumn
		r.keyOf = func(record T) string {
			key, _ := data.ReadPath(record, column)
			return convert.Display(key)
		}
	}
	return r
}

// KeyOf returns the string primary key of record.
func (r *rows[T]) KeyOf(record T) string { return r.keyOf(record) }

// TenantColumn returns the tenant column. It implements data.TenantColumnProvider.
func (r *rows[T]) TenantColumn() string { return r.tenantColumn }

// KeyColumn returns the primary key column. It implements data.KeyColumnProvider.
func (r *rows[T]) KeyColumn() string { return r.keyColumn }

// SoftDeletes reports whether SoftDeleteColumn is set. It implements data.TrashedFinder.
func (r *rows[T]) SoftDeletes() bool { return r.softDeleteColumn != "" }

// IsTrashed reports whether record is in the trash. It implements data.TrashedFinder.
func (r *rows[T]) IsTrashed(record T) bool {
	if r.softDeleteColumn == "" {
		return false
	}
	deletedAt, _ := data.ReadPath(record, r.softDeleteColumn)
	return deletedAt != nil && !reflect.ValueOf(deletedAt).IsZero()
}

// scope limits q to tenantID, to BaseScope, and to the records in or outside the trash. The
// value of trashed is "", "with", or "only".
func (r *rows[T]) scope(q *model.Builder[T], tenantID, trashed string) *model.Builder[T] {
	if r.tenantColumn != "" && tenantID != "" {
		q = q.WhereEq(r.tenantColumn, tenantID)
	}
	if r.softDeleteColumn != "" {
		switch trashed {
		case "with":
		case "only":
			q = q.WhereNotNull(r.softDeleteColumn)
		default:
			q = q.WhereNull(r.softDeleteColumn)
		}
	}
	return applyScope(q, r.baseScope)
}

// applyScope applies scope as a group, so that an OR condition in it cannot widen the
// tenant condition of q.
func applyScope[T any](q *model.Builder[T], scope func(*model.Builder[T]) *model.Builder[T]) *model.Builder[T] {
	if scope == nil {
		return q
	}
	return q.Scope(scope)
}

// first returns the record with key in q, or data.ErrNotFound.
func (r *rows[T]) first(ctx context.Context, q *model.Builder[T], key string) (T, error) {
	var zero T
	parsedKey, ok := parseColumnValue(r.keyType, key)
	if !ok {
		return zero, data.ErrNotFound
	}
	record, err := q.WhereEq(r.keyColumn, parsedKey).First(ctx)
	if db.IsNotFound(err) {
		return zero, data.ErrNotFound
	}
	if err != nil {
		return zero, fmt.Errorf("filago/data/laravelgo: find %s: %w", key, err)
	}
	return record, nil
}

// write runs change on the record with key in q, and returns data.ErrNotFound when no row
// changes.
func (r *rows[T]) write(verb, key string, q *model.Builder[T], change func(*model.Builder[T]) (int64, error)) error {
	parsedKey, ok := parseColumnValue(r.keyType, key)
	if !ok {
		return data.ErrNotFound
	}
	affected, err := change(q.WhereEq(r.keyColumn, parsedKey))
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: %s %s: %w", verb, key, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

func (r *rows[T]) softDelete(ctx context.Context, key, tenantID string) error {
	return r.write("soft delete", key, r.scope(model.Query[T](), tenantID, ""), func(q *model.Builder[T]) (int64, error) {
		return q.Update(ctx, db.Values{r.softDeleteColumn: date.Now(ctx)})
	})
}

func (r *rows[T]) restore(ctx context.Context, key, tenantID string) error {
	return r.write("restore", key, r.scope(model.Query[T](), tenantID, "only"), func(q *model.Builder[T]) (int64, error) {
		return q.Update(ctx, db.Values{r.softDeleteColumn: nil})
	})
}

func (r *rows[T]) forceDelete(ctx context.Context, key, tenantID string) error {
	return r.write("force delete", key, r.scope(model.Query[T](), tenantID, "with"), func(q *model.Builder[T]) (int64, error) {
		return q.Delete(ctx)
	})
}

// parseColumnValue converts text to a value of a column with type t. The result is false
// when the column cannot hold the text. A type that it does not know keeps the text.
func parseColumnValue(t reflect.Type, text string) (any, bool) {
	if t == nil {
		return text, true
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == reflect.TypeFor[time.Time]() {
		return convert.Time(text)
	}
	ptr := reflect.New(t)
	if value, ok := ptr.Interface().(encoding.TextUnmarshaler); ok {
		err := value.UnmarshalText([]byte(text))
		return ptr.Elem().Interface(), err == nil
	}
	v := ptr.Elem()
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, t.Bits())
		v.SetInt(n)
		return v.Interface(), err == nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(text, 10, t.Bits())
		v.SetUint(n)
		return v.Interface(), err == nil
	case reflect.String:
		v.SetString(text)
		return v.Interface(), true
	default:
		return text, true
	}
}
