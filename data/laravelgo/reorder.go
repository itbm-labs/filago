package laravelgo

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
)

// reorder puts the records in orderedKeys in that order, as data.MoveRows describes. The query
// records selects all records that share one sequence of positions.
func (r *rows[T]) reorder(ctx context.Context, records *model.Builder[T], column string, orderedKeys []string, tenantID string) error {
	if !r.columnAllowed(column) {
		return fmt.Errorf("%w: reorder %q", data.ErrInvalidColumn, column)
	}
	keys := make([]any, 0, len(orderedKeys))
	for _, key := range orderedKeys {
		if parsed, ok := parseColumnValue(r.keyType, key); ok {
			keys = append(keys, parsed)
		}
	}
	records = records.OrderBy(column).OrderBy(r.keyColumn)
	return db.Transaction(ctx, func(ctx context.Context) error {
		positions, err := r.positions(ctx, records.WhereIn(r.keyColumn, keys), column)
		if err != nil {
			return err
		}
		if data.HasEqualPositions(positions) {
			if positions, err = r.positions(ctx, records, column); err != nil {
				return err
			}
		}
		for _, row := range data.MoveRows(positions, orderedKeys) {
			record := r.scope(model.Query[T](), tenantID, "with")
			if err := r.write("reorder", row.Key, record, func(q *model.Builder[T]) (int64, error) {
				return q.Update(ctx, db.Values{column: row.Position})
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *rows[T]) positions(ctx context.Context, q *model.Builder[T], column string) ([]data.RowPosition, error) {
	records, err := q.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("filago/data/laravelgo: reorder: %w", err)
	}
	positions := make([]data.RowPosition, len(records))
	for i, record := range records {
		positions[i] = data.RowPositionOf(r.keyOf(record), record, column)
	}
	return positions, nil
}
