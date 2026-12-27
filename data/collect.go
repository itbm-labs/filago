package data

import (
	"context"
	"errors"
	"strings"
)

const collectPageSize = 500

// EachMatchingRecord calls visit for every record that matches spec, one page at a time. It
// visits each record once, and it stops at the first error. The visit function must not
// change the records, because a change can move records between the pages.
func EachMatchingRecord[T any](ctx context.Context, repo Repository[T], spec QuerySpec, visit func(key string, record T) error) error {
	if repo == nil {
		return nil
	}
	spec.Page = 1
	spec.Cursor = ""
	spec.EagerLoads = nil
	if len(spec.Sorts) == 0 {
		// Without a sort, no clause of the query can refer to these columns.
		spec.WithCounts = nil
		spec.WithAggregates = nil
	}
	if spec.PerPage <= 0 || spec.PerPage > collectPageSize {
		spec.PerPage = collectPageSize
	}

	useCursor := strings.EqualFold(spec.Pagination, "cursor")
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		page, err := repo.Paginate(ctx, spec, nil)
		if err != nil {
			return err
		}
		for _, record := range page.Items {
			key := repo.KeyOf(record)
			if _, dup := seen[key]; dup || key == "" {
				continue
			}
			seen[key] = struct{}{}
			if err := visit(key, record); err != nil {
				return err
			}
		}
		if useCursor {
			if page.NextCursor == "" {
				return nil
			}
			spec.Cursor = page.NextCursor
			continue
		}
		if len(page.Items) < spec.PerPage || (page.Total > 0 && int64(spec.Page)*int64(spec.PerPage) >= page.Total) {
			return nil
		}
		spec.Page++
	}
}

// CollectMatchingKeys returns the keys of the records that match spec, in the order of
// spec.Sorts. It returns at most maxKeys keys, or all keys when maxKeys is 0 or less.
func CollectMatchingKeys[T any](ctx context.Context, repo Repository[T], spec QuerySpec, maxKeys int) ([]string, error) {
	keys := make([]string, 0)
	if maxKeys > 0 && (spec.PerPage <= 0 || spec.PerPage > maxKeys) {
		spec.PerPage = maxKeys
	}
	err := EachMatchingRecord(ctx, repo, spec, func(key string, _ T) error {
		keys = append(keys, key)
		if maxKeys > 0 && len(keys) >= maxKeys {
			return errEnoughKeys
		}
		return nil
	})
	if err != nil && !errors.Is(err, errEnoughKeys) {
		return nil, err
	}
	return keys, nil
}

var errEnoughKeys = errors.New("filago/data: collected enough keys")
