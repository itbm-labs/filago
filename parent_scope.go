package filago

import (
	"context"
	"slices"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
)

// parentScopedRepo limits a repository to the records of one parent record, which the column
// foreignKey names. New records get the parent.
type parentScopedRepo[T any] struct {
	inner      data.Repository[T]
	foreignKey string
	parentKey  string
	tenantID   string
}

// Unwrap returns the repository that parentScopedRepo limits.
func (r *parentScopedRepo[T]) Unwrap() data.Repository[T] { return r.inner }

func (r *parentScopedRepo[T]) KeyOf(rec T) string { return r.inner.KeyOf(rec) }

func (r *parentScopedRepo[T]) Find(ctx context.Context, key, tid string) (T, error) {
	rec, err := r.inner.Find(ctx, key, tid)
	if err == nil && !r.belongsToParent(rec) {
		err = data.ErrNotFound
	}
	if err != nil {
		var zero T
		return zero, err
	}
	return rec, nil
}

func (r *parentScopedRepo[T]) FindTrashed(ctx context.Context, key, tid string) (T, bool, error) {
	rec, trashed, err := data.FindIncludingTrashed(ctx, r.inner, key, tid)
	if err == nil && !r.belongsToParent(rec) {
		err = data.ErrNotFound
	}
	if err != nil {
		var zero T
		return zero, false, err
	}
	return rec, trashed, nil
}

func (r *parentScopedRepo[T]) SoftDeletes() bool { return data.SupportsSoftDeletes(r.inner) }

func (r *parentScopedRepo[T]) IsTrashed(rec T) bool {
	return data.IsRecordTrashed(r.inner, rec)
}

func (r *parentScopedRepo[T]) Create(ctx context.Context, rec *T) error {
	if err := data.WritePath(rec, r.foreignKey, r.parentKey); err != nil {
		return err
	}
	return r.inner.Create(ctx, rec)
}

func (r *parentScopedRepo[T]) Update(ctx context.Context, rec *T) error {
	if _, err := r.Find(ctx, r.inner.KeyOf(*rec), r.tenantID); err != nil {
		return err
	}
	if err := data.WritePath(rec, r.foreignKey, r.parentKey); err != nil {
		return err
	}
	return r.inner.Update(ctx, rec)
}

func (r *parentScopedRepo[T]) Delete(ctx context.Context, key, tid string) error {
	if _, err := r.Find(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.Delete(ctx, key, tid)
}

func (r *parentScopedRepo[T]) Restore(ctx context.Context, key, tid string) error {
	if _, _, err := r.FindTrashed(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.Restore(ctx, key, tid)
}

func (r *parentScopedRepo[T]) ForceDelete(ctx context.Context, key, tid string) error {
	if _, _, err := r.FindTrashed(ctx, key, tid); err != nil {
		return err
	}
	return r.inner.ForceDelete(ctx, key, tid)
}

func (r *parentScopedRepo[T]) Reorder(ctx context.Context, col string, keys []string, tid string) error {
	for _, key := range keys {
		if _, err := r.Find(ctx, key, tid); err != nil {
			return err
		}
	}
	return r.inner.Reorder(ctx, col, keys, tid)
}

func (r *parentScopedRepo[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggs []data.AggregateRequest) (data.PageResult[T], error) {
	spec.Filters = append(slices.Clip(spec.Filters), data.FilterClause{
		Key:      r.foreignKey,
		Operator: "eq",
		Value:    r.parentKey,
	})
	return r.inner.Paginate(ctx, spec, aggs)
}

func (r *parentScopedRepo[T]) belongsToParent(rec T) bool {
	val, ok := data.ReadPath(rec, r.foreignKey)
	return ok && val != nil && convert.Display(val) == r.parentKey
}
