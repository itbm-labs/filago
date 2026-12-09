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
	id                   string
	columns              []*Column
	columnMap            map[string]*Column
	filters              []*Filter
	filterMap            map[string]*Filter
	filtersLayout        string
	groups               []GroupConfig
	tabs                 []wire.TableTab
	tabBadges            map[string]func(ctx context.Context, tenantID string) string
	headerActions        []wire.ActionDescriptor
	bulkActions          []wire.ActionDescriptor
	rowActions           RowActionFunc
	recordURL            func(ctx context.Context, record any, key string) string
	recordClasses        func(ctx context.Context, record any, key string) string
	recordAction         string
	emptyState           *wire.TableEmptyState
	defaultSort          *wire.SortState
	perPage              int
	perPageOptions       []int
	paginationMode       string // "offset" | "cursor"
	persistSession       bool
	deferLoading         bool
	deferFilters         bool
	striped              bool
	pollInterval         string
	selectAllAcrossPages bool
	deselectAfterBulk    bool
	reorderableColumns   bool
	eagerLoads           []string
	cardGrid             *wire.ResponsiveSpan
	reorderable          wire.ReorderConfig
	searchable           bool
}

// ID returns the table identifier.
func (bp *Blueprint) ID() string { return bp.id }

// Columns returns the immutable ordered top-level column list.
func (bp *Blueprint) Columns() []*Column { return bp.columns }

// Filters returns the immutable ordered filter list.
func (bp *Blueprint) Filters() []*Filter { return bp.filters }

// walkColumns traverses all columns (including children of Split/Stack/Panel layout columns) in pre-order.
func (bp *Blueprint) walkColumns(fn func(*Column)) {
	if bp == nil {
		return
	}
	walkColumnSlice(bp.columns, fn)
}

func walkColumnSlice(cols []*Column, fn func(*Column)) {
	for _, c := range cols {
		if c == nil {
			continue
		}
		fn(c)
		if len(c.children) > 0 {
			walkColumnSlice(c.children, fn)
		}
	}
}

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

// DeferFilters reports whether filter changes wait for explicit apply instead of live-reloading.
func (bp *Blueprint) DeferFilters() bool { return bp.deferFilters }

// Striped reports whether alternating row striping is enabled.
func (bp *Blueprint) Striped() bool { return bp.striped }

// PollInterval returns the optional client polling interval (e.g. "10s").
func (bp *Blueprint) PollInterval() string { return bp.pollInterval }

// SelectAllAcrossPages reports whether bulk selection may target all records matching the active query.
func (bp *Blueprint) SelectAllAcrossPages() bool { return bp.selectAllAcrossPages }

// DeselectAfterBulk reports whether selected rows clear after a bulk action completes.
func (bp *Blueprint) DeselectAfterBulk() bool { return bp.deselectAfterBulk }

// RecordAction returns the optional row click action name.
func (bp *Blueprint) RecordAction() string { return bp.recordAction }

// EagerLoads returns a copy of configured relationship eager loads.
func (bp *Blueprint) EagerLoads() []string {
	if bp == nil || len(bp.eagerLoads) == 0 {
		return nil
	}
	return append([]string(nil), bp.eagerLoads...)
}

// SearchableColumns returns all column keys marked searchable (including inside layout columns).
func (bp *Blueprint) SearchableColumns() []string {
	var cols []string
	bp.walkColumns(func(c *Column) {
		if c.searchable {
			cols = append(cols, c.key)
		}
	})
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
	if bp == nil {
		if n <= 0 {
			return 25
		}
		if n > 500 {
			return 500
		}
		return n
	}
	if n <= 0 {
		if bp.perPage > 0 {
			return bp.perPage
		}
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
	bp.walkColumns(func(col *Column) {
		for _, s := range col.summaries {
			for _, fn := range s.aggregateFuncs() {
				reqs = append(reqs, data.AggregateRequest{
					Column: col.key,
					Func:   fn,
				})
			}
		}
	})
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
		walkColumnSlice([]*Column{c}, func(col *Column) {
			b.bp.columnMap[col.key] = col
			if col.searchable {
				b.bp.searchable = true
			}
		})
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

// EmptyState configures the heading, description, icon, and call-to-action buttons shown when zero rows match.
func (b *Builder[T]) EmptyState(heading, description, icon string, actions ...wire.ActionDescriptor) *Builder[T] {
	es := &wire.TableEmptyState{
		Heading:     heading,
		Description: description,
		Icon:        icon,
	}
	if len(actions) > 0 {
		es.Actions = append([]wire.ActionDescriptor(nil), actions...)
	}
	b.bp.emptyState = es
	return b
}

// EmptyStateActions attaches call-to-action buttons to the table's empty state.
func (b *Builder[T]) EmptyStateActions(actions ...wire.ActionDescriptor) *Builder[T] {
	if len(actions) == 0 {
		return b
	}
	if b.bp.emptyState == nil {
		b.bp.emptyState = &wire.TableEmptyState{Heading: "No records found"}
	}
	b.bp.emptyState.Actions = append(b.bp.emptyState.Actions, actions...)
	return b
}

// RecordURL resolves a clickable row navigation URL for each record.
func (b *Builder[T]) RecordURL(fn func(ctx context.Context, record T, key string) string) *Builder[T] {
	if fn == nil {
		b.bp.recordURL = nil
		return b
	}
	b.bp.recordURL = func(ctx context.Context, record any, key string) string {
		if typed, ok := record.(T); ok {
			return fn(ctx, typed, key)
		}
		if ptr, ok := record.(*T); ok && ptr != nil {
			return fn(ctx, *ptr, key)
		}
		return ""
	}
	return b
}

// RecordClasses computes conditional CSS class names applied to each rendered table row.
func (b *Builder[T]) RecordClasses(fn func(record T) string) *Builder[T] {
	if fn == nil {
		b.bp.recordClasses = nil
		return b
	}
	b.bp.recordClasses = func(_ context.Context, record any, _ string) string {
		if typed, ok := record.(T); ok {
			return fn(typed)
		}
		if ptr, ok := record.(*T); ok && ptr != nil {
			return fn(*ptr)
		}
		return ""
	}
	return b
}

// RecordAction configures the action name triggered when clicking a table row.
func (b *Builder[T]) RecordAction(name string) *Builder[T] {
	b.bp.recordAction = name
	return b
}

// Poll enables automatic client-side table refresh polling (e.g., "10s", "30s").
func (b *Builder[T]) Poll(interval string) *Builder[T] {
	b.bp.pollInterval = strings.TrimSpace(interval)
	return b
}

// Striped toggles alternating zebra row striping.
func (b *Builder[T]) Striped(v ...bool) *Builder[T] {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	b.bp.striped = val
	return b
}

// DeferFilters defers filter submission until the user explicitly clicks Apply.
func (b *Builder[T]) DeferFilters(v ...bool) *Builder[T] {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	b.bp.deferFilters = val
	return b
}

// SelectAllAcrossPages enables selecting all matching records across every page for bulk actions.
func (b *Builder[T]) SelectAllAcrossPages(v ...bool) *Builder[T] {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	b.bp.selectAllAcrossPages = val
	return b
}

// DeselectAfterBulk clears row selection checkboxes after a bulk action completes.
func (b *Builder[T]) DeselectAfterBulk(v ...bool) *Builder[T] {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	b.bp.deselectAfterBulk = val
	return b
}

// ReorderableColumns allows users to reorder visible table columns in the column manager UI.
func (b *Builder[T]) ReorderableColumns(v ...bool) *Builder[T] {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	b.bp.reorderableColumns = val
	return b
}

// EagerLoad appends relationship names to eager load on every paginated query.
func (b *Builder[T]) EagerLoad(relations ...string) *Builder[T] {
	for _, rel := range relations {
		rel = strings.TrimSpace(rel)
		if rel != "" {
			b.bp.eagerLoads = append(b.bp.eagerLoads, rel)
		}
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
	ExplicitKeys  map[string]bool
	ResetSession  bool
}

// BuildQuerySpec compiles RequestParams against the immutable Blueprint AST into a
// server-validated data.QuerySpec (zero raw client SQL identifiers), active sort state,
// active filter values (including defaults), and removable filter indicators.
// Shared by ExecuteWithRecords and bulk "select all across pages" handlers.
func (bp *Blueprint) BuildQuerySpec(params RequestParams) (data.QuerySpec, *wire.SortState, map[string]any, []wire.FilterIndicator) {
	if bp == nil {
		return data.QuerySpec{}, nil, make(map[string]any), nil
	}

	groupBy := ""
	if params.GroupBy != "" && bp.GroupByKey(params.GroupBy) {
		groupBy = params.GroupBy
	}

	var eagerLoads []string
	if len(bp.eagerLoads) > 0 {
		seenEager := make(map[string]struct{}, len(bp.eagerLoads))
		for _, rel := range bp.eagerLoads {
			if _, dup := seenEager[rel]; !dup {
				seenEager[rel] = struct{}{}
				eagerLoads = append(eagerLoads, rel)
			}
		}
	}

	var withCounts []string
	var withAggregates []data.RelationAggregate
	seenCounts := make(map[string]struct{})
	seenAggs := make(map[data.RelationAggregate]struct{})
	bp.walkColumns(func(col *Column) {
		if col.relAgg == nil {
			return
		}
		if col.relAgg.Func == "count" {
			if _, dup := seenCounts[col.relAgg.Relation]; !dup {
				seenCounts[col.relAgg.Relation] = struct{}{}
				withCounts = append(withCounts, col.relAgg.Relation)
			}
			return
		}
		agg := *col.relAgg
		if _, dup := seenAggs[agg]; !dup {
			seenAggs[agg] = struct{}{}
			withAggregates = append(withAggregates, agg)
		}
	})

	spec := data.QuerySpec{
		TenantID:       params.TenantID,
		TabKey:         params.Tab,
		Search:         strings.TrimSpace(params.Search),
		SearchColumns:  bp.SearchableColumns(),
		GroupBy:        groupBy,
		Pagination:     bp.paginationMode,
		Page:           params.Page,
		PerPage:        bp.NormalizePerPage(params.PerPage),
		Cursor:         params.Cursor,
		EagerLoads:     eagerLoads,
		WithCounts:     withCounts,
		WithAggregates: withAggregates,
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
		dir := "asc"
		if strings.EqualFold(bp.defaultSort.Direction, "desc") {
			dir = "desc"
		}
		activeSort = &wire.SortState{Column: bp.defaultSort.Column, Direction: dir}
		spec.Sorts = []data.SortSpec{{Column: bp.defaultSort.Column, Direction: dir}}
	}

	// Translate registered filters into QuerySpec clauses + removable filter indicators.
	// Apply Filter.defaultVal when the filter key is absent unless filters were explicitly cleared.
	var indicators []wire.FilterIndicator
	activeFilters := make(map[string]any)
	explicitlyClearedAll := params.ExplicitKeys != nil && params.ExplicitKeys["filters"] && len(params.Filters) == 0

	for _, f := range bp.filters {
		rawVal, exists := params.Filters[f.key]
		if !exists {
			if !f.hasDefault || explicitlyClearedAll || (params.ExplicitKeys != nil && params.ExplicitKeys["clear_filter:"+f.key]) {
				continue
			}
			rawVal = f.defaultVal
		}
		if rawVal == nil || rawVal == "" {
			continue
		}
		if f.kind == "trashed" {
			mode := fmt.Sprint(rawVal)
			if mode == "with" || mode == "only" {
				spec.Trashed = mode
				activeFilters[f.key] = mode
				indicators = append(indicators, f.singleIndicator(mode, fmt.Sprintf("%s: %s", f.label, mode))...)
			}
			continue
		}
		clauses, inds := f.compileAll(rawVal, bp)
		if len(clauses) > 0 {
			spec.Filters = append(spec.Filters, clauses...)
			activeFilters[f.key] = rawVal
			indicators = append(indicators, inds...)
		}
	}

	return spec, activeSort, activeFilters, indicators
}

// Execute runs bp against repo using server-validated RequestParams and returns a wire.TablePayload.
func Execute[T any](ctx context.Context, bp *Blueprint, repo data.Repository[T], params RequestParams) (wire.TablePayload, error) {
	payload, _, err := ExecuteWithRecords(ctx, bp, repo, params)
	return payload, err
}

// ExecuteWithRecords runs bp against repo using server-validated RequestParams and returns
// both the serialized wire.TablePayload and the loaded page records so callers can evaluate
// per-row policies without issuing N+1 repo.Find queries.
func ExecuteWithRecords[T any](ctx context.Context, bp *Blueprint, repo data.Repository[T], params RequestParams) (wire.TablePayload, []T, error) {
	if bp == nil {
		return wire.TablePayload{}, nil, fmt.Errorf("filago/table: blueprint is nil")
	}

	// Build server-validated QuerySpec (Security Invariant #5: zero raw client SQL column names).
	spec, activeSort, activeFilters, indicators := bp.BuildQuerySpec(params)

	pageRes, err := repo.Paginate(ctx, spec, bp.AggregateRequests())
	if err != nil {
		return wire.TablePayload{}, nil, fmt.Errorf("filago/table: paginate %q: %w", bp.id, err)
	}

	// Serialize columns (including nested layout children) honoring toggle visibility.
	wireCols := make([]wire.TableColumn, 0, len(bp.columns))
	var hiddenCols []string
	for _, col := range bp.columns {
		if col == nil {
			continue
		}
		visible := col.resolveVisible(params.HiddenColumns)
		if !visible {
			hiddenCols = append(hiddenCols, col.key)
		}
		wireCols = append(wireCols, col.toWire(visible, params.HiddenColumns, &hiddenCols))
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
		if g.Key == spec.GroupBy {
			activeGroup = &bp.groups[i]
		}
	}

	// Serialize rows, evaluating all leaf columns (including those inside Split/Stack/Panel layouts).
	wireRows := make([]wire.TableRow, 0, len(pageRes.Items))
	for _, item := range pageRes.Items {
		key := repo.KeyOf(item)
		cells := make(map[string]wire.CellValue, len(bp.columnMap))
		bp.walkColumns(func(col *Column) {
			if !col.isLayout() {
				cells[col.key] = col.evaluateCell(ctx, item)
			}
		})
		var rowActs []wire.ActionDescriptor
		if bp.rowActions != nil {
			rowActs = bp.rowActions(ctx, item, key)
		}
		rowURL := ""
		if bp.recordURL != nil {
			rowURL = bp.recordURL(ctx, item, key)
		}
		rowClasses := ""
		if bp.recordClasses != nil {
			rowClasses = bp.recordClasses(ctx, item, key)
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
			Key:          key,
			Group:        groupVal,
			URL:          rowURL,
			Classes:      rowClasses,
			RecordAction: bp.recordAction,
			Trashed:      data.IsRecordTrashed(repo, item),
			Cells:        cells,
			Actions:      rowActs,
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

	var headerActions []wire.ActionDescriptor
	if len(bp.headerActions) > 0 {
		headerActions = append([]wire.ActionDescriptor(nil), bp.headerActions...)
	}
	var bulkActions []wire.ActionDescriptor
	if len(bp.bulkActions) > 0 {
		bulkActions = append([]wire.ActionDescriptor(nil), bp.bulkActions...)
	}
	var perPageOpts []int
	if len(bp.perPageOptions) > 0 {
		perPageOpts = append([]int(nil), bp.perPageOptions...)
	}

	return wire.TablePayload{
		TableID:              bp.id,
		ContextToken:         params.ContextToken,
		PersistSession:       bp.persistSession,
		DeferLoading:         bp.deferLoading,
		DeferFilters:         bp.deferFilters,
		Striped:              bp.striped,
		PollInterval:         bp.pollInterval,
		SelectAllAcrossPages: bp.selectAllAcrossPages,
		DeselectAfterBulk:    bp.deselectAfterBulk,
		ReorderableColumns:   bp.reorderableColumns,
		HiddenColumns:        hiddenCols,
		EmptyState:           cloneEmptyState(bp.emptyState),
		CardGrid:             bp.cardGrid,
		Reorderable:          bp.reorderable,
		Tabs:                 wireTabs,
		Query: wire.TableQueryState{
			Tab:     params.Tab,
			Search:  spec.Search,
			Sort:    activeSort,
			Filters: activeFilters,
			GroupBy: spec.GroupBy,
		},
		ActiveIndicators: indicators,
		Columns:          wireCols,
		FiltersSchema:    filtersLayout,
		HeaderActions:    headerActions,
		BulkActions:      bulkActions,
		Rows:             wireRows,
		Groups:           wireGroups,
		Summaries:        summaries,
		Pagination: wire.PaginationState{
			Mode:           bp.paginationMode,
			Page:           pageRes.Page,
			PerPage:        pageRes.PerPage,
			PerPageOptions: perPageOpts,
			Total:          pageRes.Total,
			NextCursor:     pageRes.NextCursor,
		},
	}, pageRes.Items, nil
}

func cloneEmptyState(src *wire.TableEmptyState) *wire.TableEmptyState {
	if src == nil {
		return nil
	}
	cp := *src
	if len(src.Actions) > 0 {
		cp.Actions = append([]wire.ActionDescriptor(nil), src.Actions...)
	}
	return &cp
}
