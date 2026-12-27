package laravelgo

import (
	"cmp"
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
)

// UniqueCheck returns a validation callback compatible with schema.UniqueCheckFunc
// backed by go.laravel.com/model. It returns (true, nil) when value is unique
// (no conflicting row exists) and (false, nil) when a duplicate row exists.
func UniqueCheck[T any](column, keyColumn, tenantColumn string) func(ctx context.Context, tenantID, ignoreRecordKey string, value any) (bool, error) {
	keyColumn = cmp.Or(keyColumn, "id")
	keyType, keyExists := columnType(reflect.TypeFor[T](), keyColumn)
	find := newValueLookup[T](column, tenantColumn)

	return func(ctx context.Context, tenantID, ignoreRecordKey string, value any) (bool, error) {
		if ignoreRecordKey != "" && !keyExists {
			return false, fmt.Errorf("%w: key column %q", data.ErrInvalidColumn, keyColumn)
		}
		found, err := find(ctx, tenantID, value, func(q *model.Builder[T]) *model.Builder[T] {
			if key, ok := parseColumnValue(keyType, ignoreRecordKey); ok && ignoreRecordKey != "" {
				return q.WhereNe(keyColumn, key)
			}
			return q
		})
		return !found && err == nil, err
	}
}

// ExistsCheck returns a validation callback compatible with schema.ExistsCheckFunc
// backed by go.laravel.com/model. It returns (true, nil) when at least one row
// matching value exists (scoped to tenantID when tenantColumn and tenantID are non-empty).
func ExistsCheck[T any](column, tenantColumn string) func(ctx context.Context, tenantID string, value any) (bool, error) {
	find := newValueLookup[T](cmp.Or(column, "id"), tenantColumn)
	return func(ctx context.Context, tenantID string, value any) (bool, error) {
		return find(ctx, tenantID, value, nil)
	}
}

// newValueLookup returns a function that reports whether a row has value in column.
func newValueLookup[T any](column, tenantColumn string) func(ctx context.Context, tenantID string, value any, scope func(*model.Builder[T]) *model.Builder[T]) (bool, error) {
	modelType := reflect.TypeFor[T]()
	valueType, columnExists := columnType(modelType, column)
	_, tenantExists := columnType(modelType, tenantColumn)

	return func(ctx context.Context, tenantID string, value any, scope func(*model.Builder[T]) *model.Builder[T]) (bool, error) {
		if !columnExists {
			return false, fmt.Errorf("%w: column %q", data.ErrInvalidColumn, column)
		}
		if tenantColumn != "" && !tenantExists {
			return false, fmt.Errorf("%w: tenant column %q", data.ErrInvalidColumn, tenantColumn)
		}
		if text, ok := value.(string); ok {
			// No row can have a value that does not fit the column.
			if value, ok = parseColumnValue(valueType, text); !ok {
				return false, nil
			}
		}
		q := model.Query[T]().WhereEq(column, value)
		if tenantColumn != "" && tenantID != "" {
			q = q.WhereEq(tenantColumn, tenantID)
		}
		found, err := applyScope(q, scope).Exists(ctx)
		if err != nil {
			return false, fmt.Errorf("filago/data/laravelgo: find value in %s: %w", column, err)
		}
		return found, nil
	}
}
