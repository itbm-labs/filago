package data

import (
	"slices"

	"github.com/itbm-labs/filago/internal/convert"
)

// RowPosition is the value of the sort column of one record.
type RowPosition struct {
	Key      string
	Position int64
}

// RowPositionOf reads the position of record from column. An empty value is position 0.
func RowPositionOf(key string, record any, column string) RowPosition {
	value, _ := ReadPath(record, column)
	position, _ := convert.Float(value)
	return RowPosition{Key: key, Position: int64(position)}
}

// MoveRows puts the records in orderedKeys in that order and returns the records whose
// position changes. The records exchange the positions that they have now, so records on
// other pages of the table do not move. rows has the records in their current order. When two
// of them have the same position, all rows get new positions from 1 first.
func MoveRows(rows []RowPosition, orderedKeys []string) []RowPosition {
	positions := make(map[string]int64, len(rows))
	next := make(map[string]int64, len(rows))
	renumber := HasEqualPositions(rows)
	var slots []int64
	for i, row := range rows {
		positions[row.Key] = row.Position
		if renumber {
			row.Position = int64(i) + 1
		}
		next[row.Key] = row.Position
		if slices.Contains(orderedKeys, row.Key) {
			slots = append(slots, row.Position)
		}
	}
	slices.Sort(slots)
	placed := make(map[string]struct{}, len(slots))
	for _, key := range orderedKeys {
		if _, known := next[key]; !known {
			continue
		}
		if _, duplicate := placed[key]; duplicate {
			continue
		}
		next[key] = slots[len(placed)]
		placed[key] = struct{}{}
	}

	var changed []RowPosition
	for _, row := range rows {
		if next[row.Key] != positions[row.Key] {
			changed = append(changed, RowPosition{Key: row.Key, Position: next[row.Key]})
		}
	}
	return changed
}

// HasEqualPositions reports whether two rows have the same position, for example because
// nobody ordered the records yet.
func HasEqualPositions(rows []RowPosition) bool {
	seen := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		seen[row.Position] = struct{}{}
	}
	return len(seen) < len(rows)
}
