// Package table implements Filago's immutable Table Blueprint AST, display and inline
// editable columns, filters, nested QueryBuilder, summaries, grouping, ListRecords tabs,
// session preference persistence, and optimistic inline cell mutations.
package table

import (
	"context"
	"fmt"
	"strings"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// Tab defines a named ListRecords filter tab synced via the ?tab= query string.
type Tab[T any] struct {
	Key     string
	Label   string
	Icon    string
	Color   string
	Badge   string
	BadgeFn func(ctx context.Context, tenantID string) string
}

// GroupConfig configures row grouping options for a Table.
type GroupConfig struct {
	Key         string
	Label       string
	Description string
	Collapsible bool
	ValueOf     func(record any) string
}

// RowActionFunc resolves lightweight ActionDescriptors for an individual table row.
// Action modal schemas are NEVER serialized here (hydrated lazily on /_action/mount).
type RowActionFunc func(ctx context.Context, record any, key string) []wire.ActionDescriptor

// Blueprint is an immutable, boot-compiled Table definition safe for concurrent HTTP requests.
type Blueprint struct {
	id             string
	columns        []*Column
	columnMap      map[string]*Column
	filters        []*Filter
	filterMap      map[string]*Filter
	filtersLayout  string
	groups         []GroupConfig
	tabs           []wire.TableTab
	tabBadges      map[string]func(ctx context.Context, tenantID string) string
	headerActions  []wire.ActionDescriptor
	bulkActions    []wire.ActionDescriptor
	rowActions     RowActionFunc
	defaultSort    *wire.SortState
	perPage        int
	perPageOptions []int
	paginationMode string // "offset" | "cursor"
	persistSession bool
	deferLoading   bool
	cardGrid       *wire.ResponsiveSpan
	reorderable    wire.ReorderConfig
	searchable     bool
}

// ID returns the table identifier.
func (bp *Blueprint) ID() string { return bp.id }

// Columns returns the immutable ordered column list.
func (bp *Blueprint) Columns() []*Column { return bp.columns }

// ColumnByKey looks up a column definition strictly from the server AST registry.
func (bp *Blueprint) ColumnByKey(key string) (*Column, bool) {
	if bp == nil {
		return nil, false
	}
	c, ok := bp.columnMap[key]
	return c, ok
}

// FilterByKey looks up a filter definition strictly from the server AST registry.
func (bp *Blueprint) FilterByKey(key string) (*Filter, bool) {
	if bp == nil {
		return nil, false
	}
	f, ok := bp.filterMap[key]
	return f, ok
}

// ReorderConfig returns the drag-and-drop reorder configuration.
func (bp *Blueprint) ReorderConfig() wire.ReorderConfig { return bp.reorderable }

// PersistSession reports whether user query preferences persist across visits.
func (bp *Blueprint) PersistSession() bool { return bp.persistSession }

// DeferLoading reports whether initial table rows defer until client hydration.
func (bp *Blueprint) DeferLoading() bool { return bp.deferLoading }

// SearchableColumns returns all column keys marked searchable.
func (bp *Blueprint) SearchableColumns() []string {
	var cols []string
	for _, c := range bp.columns {
		if c.searchable {
			cols = append(cols, c.key)
		}
	}
	return cols
}

// GroupByKey reports whether key is a registered server-side grouping option.
func (bp *Blueprint) GroupByKey(key string) bool {
	if bp == nil || key == "" {
		return false
	}
	for _, g := range bp.groups {
		if g.Key == key {
			return true
		}
	}
	return false
}

// NormalizePerPage clamps a client-requested page size to the configured
// default/options range (and a hard safety ceiling).
func (bp *Blueprint) NormalizePerPage(n int) int {
	if bp == nil || n <= 0 {
		return 25
	}
	max := bp.perPage
	for _, opt := range bp.perPageOptions {
		if opt > max {
			max = opt
		}
	}
	if max <= 0 || max > 500 {
		max = 500
	}
	if n > max {
		return max
	}
	return n
}

// AggregateRequests collects all column summary aggregate requests defined on this table.
func (bp *Blueprint) AggregateRequests() []data.AggregateRequest {
	var reqs []data.AggregateRequest
	for _, col := range bp.columns {
		for _, s := range col.summaries {
			for _, fn := range s.aggregateFuncs() {
				reqs = append(reqs, data.AggregateRequest{
					Column: col.key,
					Func:   fn,
				})
			}
		}
	}
	return reqs
}

// Builder constructs an immutable table.Blueprint for record type T.
type Builder[T any] struct {
	bp *Blueprint
}

// NewBuilder creates a typed table Builder[T].
func NewBuilder[T any](tableID string) *Builder[T] {
	return &Builder[T]{
		bp: &Blueprint{
			id:             tableID,
			columnMap:      make(map[string]*Column),
			filterMap:      make(map[string]*Filter),
			filtersLayout:  "dropdown",
			tabBadges:      make(map[string]func(ctx context.Context, tenantID string) string),
			perPage:        25,
			perPageOptions: []int{10, 25, 50, 100},
			paginationMode: "offset",
		},
	}
}

func (b *Builder[T]) Columns(cols ...*Column) *Builder[T] {
	for _, c := range cols {
		if c == nil {
			continue
		}
		b.bp.columns = append(b.bp.columns, c)
		b.bp.columnMap[c.key] = c
		if c.searchable {
			b.bp.searchable = true
		}
	}
	return b
}

func (b *Builder[T]) Filters(filters ...*Filter) *Builder[T] {
	for _, f := range filters {
		if f == nil {
			continue
		}
		b.bp.filters = append(b.bp.filters, f)
		b.bp.filterMap[f.key] = f
	}
	return b
}

func (b *Builder[T]) FiltersLayout(layout string) *Builder[T] {
	b.bp.filtersLayout = layout
	return b
}

func (b *Builder[T]) Groups(groups ...GroupConfig) *Builder[T] {
	b.bp.groups = append(b.bp.groups, groups...)
	return b
}

func (b *Builder[T]) Tabs(tabs ...Tab[T]) *Builder[T] {
	for _, t := range tabs {
		b.bp.tabs = append(b.bp.tabs, wire.TableTab{
			Key:   t.Key,
			Label: t.Label,
			Badge: t.Badge,
			Color: t.Color,
			Icon:  t.Icon,
		})
		if t.BadgeFn != nil {
			b.bp.tabBadges[t.Key] = t.BadgeFn
		}
	}
	return b
}

func (b *Builder[T]) HeaderActions(actions ...wire.ActionDescriptor) *Builder[T] {
	b.bp.headerActions = append(b.bp.headerActions, actions...)
	return b
}

func (b *Builder[T]) BulkActions(actions ...wire.ActionDescriptor) *Builder[T] {
	b.bp.bulkActions = append(b.bp.bulkActions, actions...)
	return b
}

func (b *Builder[T]) RowActions(fn func(ctx context.Context, record T, key string) []wire.ActionDescriptor) *Builder[T] {
	b.bp.rowActions = func(ctx context.Context, record any, key string) []wire.ActionDescriptor {
		if typed, ok := record.(T); ok {
			return fn(ctx, typed, key)
		}
		if ptr, ok := record.(*T); ok && ptr != nil {
			return fn(ctx, *ptr, key)
		}
		return nil
	}
	return b
}

func (b *Builder[T]) DefaultSort(column, direction string) *Builder[T] {
	b.bp.defaultSort = &wire.SortState{Column: column, Direction: strings.ToLower(direction)}
	return b
}

func (b *Builder[T]) PerPage(n int, options ...int) *Builder[T] {
	if n > 0 {
		b.bp.perPage = n
	}
	if len(options) > 0 {
		b.bp.perPageOptions = options
	}
	return b
}

func (b *Builder[T]) PaginationMode(mode string) *Builder[T] {
	if mode == "cursor" || mode == "offset" {
		b.bp.paginationMode = mode
	}
	return b
}

func (b *Builder[T]) PersistSession(enabled ...bool) *Builder[T] {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	b.bp.persistSession = v
	return b
}

func (b *Builder[T]) DeferLoading(enabled ...bool) *Builder[T] {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	b.bp.deferLoading = v
	return b
}

func (b *Builder[T]) CardGrid(span wire.ResponsiveSpan) *Builder[T] {
	s := span
	b.bp.cardGrid = &s
	return b
}

func (b *Builder[T]) Reorderable(column string) *Builder[T] {
	b.bp.reorderable = wire.ReorderConfig{Enabled: true, Column: column}
	return b
}

// Build freezes and returns the immutable Table Blueprint.
func (b *Builder[T]) Build() *Blueprint {
	return b.bp
}

// RequestParams carries parsed table request parameters (URL query + optional session state).
type RequestParams struct {
	TenantID      string
	Tab           string
	Search        string
	SortColumn    string
	SortDirection string
	Filters       map[string]any
	GroupBy       string
	HiddenColumns map[string]bool
	Page          int
	PerPage       int
	Cursor        string
	ContextToken  string
}

// Execute runs bp against repo using server-validated RequestParams and returns a wire.TablePayload.
func Execute[T any](ctx context.Context, bp *Blueprint, repo data.Repository[T], params RequestParams) (wire.TablePayload, error) {
	if bp == nil {
		return wire.TablePayload{}, fmt.Errorf("filago/table: blueprint is nil")
	}

	// Build server-validated QuerySpec (Security Invariant #4: zero raw client SQL column names).
	groupBy := ""
	if params.GroupBy != "" && bp.GroupByKey(params.GroupBy) {
		groupBy = params.GroupBy
	}
	spec := data.QuerySpec{
		TenantID:      params.TenantID,
		TabKey:        params.Tab,
		Search:        strings.TrimSpace(params.Search),
		SearchColumns: bp.SearchableColumns(),
		GroupBy:       groupBy,
		Pagination:    bp.paginationMode,
		Page:          params.Page,
		PerPage:       bp.NormalizePerPage(params.PerPage),
		Cursor:        params.Cursor,
	}
	if spec.PerPage <= 0 {
		spec.PerPage = bp.perPage
	}
	if spec.Page <= 0 {
		spec.Page = 1
	}

	// Validate sort column against AST registry.
	var activeSort *wire.SortState
	if params.SortColumn != "" {
		if col, ok := bp.ColumnByKey(params.SortColumn); ok && col.sortable {
			dir := "asc"
			if strings.EqualFold(params.SortDirection, "desc") {
				dir = "desc"
			}
			activeSort = &wire.SortState{Column: col.key, Direction: dir}
			spec.Sorts = []data.SortSpec{{Column: col.key, Direction: dir}}
		}
	} else if bp.defaultSort != nil {
		activeSort = &wire.SortState{Column: bp.defaultSort.Column, Direction: bp.defaultSort.Direction}
		spec.Sorts = []data.SortSpec{{Column: bp.defaultSort.Column, Direction: bp.defaultSort.Direction}}
	}

	// Translate registered filters into QuerySpec clauses + removable filter indicators.
	var indicators []wire.FilterIndicator
	activeFilters := make(map[string]any)
	for _, f := range bp.filters {
		rawVal, exists := params.Filters[f.key]
		if !exists || rawVal == nil || rawVal == "" {
			continue
		}
		if f.kind == "trashed" {
			mode := fmt.Sprint(rawVal)
			if mode == "with" || mode == "only" {
				spec.Trashed = mode
				activeFilters[f.key] = mode
				indicators = append(indicators, wire.FilterIndicator{
					Filter:    f.key,
					Label:     fmt.Sprintf("%s: %s", f.label, mode),
					RemoveKey: f.key,
				})
			}
			continue
		}
		clauses, ind := f.compile(rawVal, bp)
		if len(clauses) > 0 {
			spec.Filters = append(spec.Filters, clauses...)
			activeFilters[f.key] = rawVal
			if ind != nil {
				indicators = append(indicators, *ind)
			}
		}
	}

	pageRes, err := repo.Paginate(ctx, spec, bp.AggregateRequests())
	if err != nil {
		return wire.TablePayload{}, fmt.Errorf("filago/table: paginate %q: %w", bp.id, err)
	}

	// Serialize columns honoring toggle visibility.
	wireCols := make([]wire.TableColumn, 0, len(bp.columns))
	for _, col := range bp.columns {
		visible := !col.hiddenByDefault
		if params.HiddenColumns != nil {
			if hidden, explicit := params.HiddenColumns[col.key]; explicit && col.toggleable {
				visible = !hidden
			}
		}
		wireCols = append(wireCols, col.toWire(visible))
	}

	// Find active group resolver if GroupBy matches a registered GroupConfig.
	var activeGroup *GroupConfig
	wireGroups := make([]wire.TableGroup, 0, len(bp.groups))
	for i := range bp.groups {
		g := bp.groups[i]
		wireGroups = append(wireGroups, wire.TableGroup{
			Key:         g.Key,
			Label:       g.Label,
			Description: g.Description,
			Collapsible: g.Collapsible,
		})
		if g.Key == groupBy {
			activeGroup = &bp.groups[i]
		}
	}

	// Serialize rows and per-row lightweight action descriptors.
	wireRows := make([]wire.TableRow, 0, len(pageRes.Items))
	for _, item := range pageRes.Items {
		key := repo.KeyOf(item)
		cells := make(map[string]wire.CellValue, len(bp.columns))
		for _, col := range bp.columns {
			cells[col.key] = col.evaluateCell(item)
		}
		var rowActs []wire.ActionDescriptor
		if bp.rowActions != nil {
			rowActs = bp.rowActions(ctx, item, key)
		}
		groupVal := ""
		if activeGroup != nil {
			if activeGroup.ValueOf != nil {
				groupVal = activeGroup.ValueOf(item)
			} else if v, ok := data.ReadPath(item, activeGroup.Key); ok && v != nil {
				groupVal = fmt.Sprint(v)
			}
		}
		wireRows = append(wireRows, wire.TableRow{
			Key:     key,
			Group:   groupVal,
			Cells:   cells,
			Actions: rowActs,
		})
	}

	// Evaluate ListRecords tabs + dynamic badges.
	wireTabs := make([]wire.TableTab, len(bp.tabs))
	for i, t := range bp.tabs {
		t.Active = t.Key == params.Tab || (params.Tab == "" && i == 0)
		if fn, ok := bp.tabBadges[t.Key]; ok {
			t.Badge = fn(ctx, params.TenantID)
		}
		wireTabs[i] = t
	}

	// Evaluate filter schema nodes for UI rendering.
	var filtersLayout *wire.FiltersLayout
	if len(bp.filters) > 0 {
		ec := schema.NewEvalContext(ctx)
		ec.TenantID = params.TenantID
		ec.State = activeFilters
		nodes := make([]wire.SchemaNode, 0, len(bp.filters))
		for _, f := range bp.filters {
			nodes = append(nodes, f.toSchemaNode(ec))
		}
		filtersLayout = &wire.FiltersLayout{
			Layout: bp.filtersLayout,
			Nodes:  nodes,
		}
	}

	// Format column summaries.
	summaries := formatSummaries(bp, pageRes.Summaries)

	return wire.TablePayload{
		TableID:        bp.id,
		ContextToken:   params.ContextToken,
		PersistSession: bp.persistSession,
		CardGrid:       bp.cardGrid,
		Reorderable:    bp.reorderable,
		Tabs:           wireTabs,
		Query: wire.TableQueryState{
			Tab:     params.Tab,
			Search:  spec.Search,
			Sort:    activeSort,
			Filters: activeFilters,
			GroupBy: groupBy,
		},
		ActiveIndicators: indicators,
		Columns:          wireCols,
		FiltersSchema:    filtersLayout,
		HeaderActions:    bp.headerActions,
		BulkActions:      bp.bulkActions,
		Rows:             wireRows,
		Groups:           wireGroups,
		Summaries:        summaries,
		Pagination: wire.PaginationState{
			Mode:           bp.paginationMode,
			Page:           pageRes.Page,
			PerPage:        pageRes.PerPage,
			PerPageOptions: bp.perPageOptions,
			Total:          pageRes.Total,
			NextCursor:     pageRes.NextCursor,
		},
	}, nil
}
