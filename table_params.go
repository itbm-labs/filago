package filago

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

// queryStateToRequestParams returns the parameters for the table state that a client sends
// with a bulk action.
func queryStateToRequestParams(tenantID string, q *wire.TableQueryState) table.RequestParams {
	params := table.RequestParams{TenantID: tenantID}
	if q == nil {
		return params
	}
	params.Tab = q.Tab
	params.Search = q.Search
	if q.Sort != nil {
		params.SortColumn = q.Sort.Column
		params.SortDirection = q.Sort.Direction
	}
	params.Filters = q.Filters
	params.ExplicitKeys = map[string]bool{"filters": true}
	params.GroupBy = q.GroupBy
	return params
}

// parseTableQueryParams returns base with the table state in the query string of r.
func parseTableQueryParams(r *web.Request, base table.RequestParams) table.RequestParams {
	q := r.URL.Query()
	if len(q) == 0 {
		return base
	}

	base.ExplicitKeys = maps.Clone(base.ExplicitKeys)
	if base.ExplicitKeys == nil {
		base.ExplicitKeys = make(map[string]bool, len(q))
	}
	for name, field := range map[string]*string{
		"tab":      &base.Tab,
		"search":   &base.Search,
		"sort":     &base.SortColumn,
		"dir":      &base.SortDirection,
		"group_by": &base.GroupBy,
		"cursor":   &base.Cursor,
	} {
		if q.Has(name) {
			*field = q.Get(name)
		}
	}
	for name, field := range map[string]*int{"page": &base.Page, "per_page": &base.PerPage} {
		if n, err := strconv.Atoi(q.Get(name)); err == nil && n > 0 {
			*field = n
		}
	}
	if q.Has("filters") {
		// A value that is not a JSON object clears the filters.
		base.Filters = make(map[string]any)
		if err := json.Unmarshal([]byte(q.Get("filters")), &base.Filters); err != nil {
			base.Filters = make(map[string]any)
		}
	}
	if q.Has("hidden_columns") {
		base.HiddenColumns = make(map[string]bool)
		for column := range strings.SplitSeq(q.Get("hidden_columns"), ",") {
			if column = strings.TrimSpace(column); column != "" {
				base.HiddenColumns[column] = true
			}
		}
	}
	base.ResetSession = base.ResetSession || q.Get("reset_table") == "1"
	for name := range q {
		base.ExplicitKeys[name] = true
	}
	return base
}
