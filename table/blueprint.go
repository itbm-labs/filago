// Package table implements Filago's immutable Table Blueprint AST, display and inline
// editable columns, filters, nested QueryBuilder, summaries, grouping, ListRecords tabs,
// session preference persistence, and optimistic inline cell mutations.
package table

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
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
	// ValueOf gives the group of a record. The default is the value of the Key column.
	ValueOf func(record any) string
	// SortColumn is the column that puts the records of a group together. The default is
	// Key when ValueOf is not set. Without a column, the table groups only the records of
	// the page.
	SortColumn string
}

func (g GroupConfig) sortColumn() string {
	if g.SortColumn == "" && g.ValueOf == nil {
		return g.Key
	}
	return g.SortColumn
}

func (g GroupConfig) groupOf(record any) string {
	if g.ValueOf != nil {
		return g.ValueOf(record)
	}
	value, _ := data.ReadPath(record, g.Key)
	return convert.Display(value)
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
}

// ID returns the table identifier.
func (bp *Blueprint) ID() string { return bp.id }

// Columns returns the immutable ordered top-level column list.
func (bp *Blueprint) Columns() []*Column { return bp.columns }

// Filters returns the immutable ordered filter list.
func (bp *Blueprint) Filters() []*Filter { return bp.filters }

// allColumns returns the columns, and the columns inside the layout columns, in order.
func (bp *Blueprint) allColumns() iter.Seq[*Column] {
	return func(yield func(*Column) bool) { yieldColumns(bp.columns, yield) }
}

func yieldColumns(columns []*Column, yield func(*Column) bool) bool {
	for _, c := range columns {
		if !yield(c) || !yieldColumns(c.children, yield) {
			return false
		}
	}
	return true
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
	if bp == nil {
		return nil
	}
	return slices.Clone(bp.eagerLoads)
}

// SearchableColumns returns all column keys marked searchable (including inside layout columns).
func (bp *Blueprint) SearchableColumns() []string {
	var keys []string
	for c := range bp.allColumns() {
		if c.searchable {
			keys = append(keys, c.key)
		}
	}
	return keys
}

// GroupByKey reports whether key is a registered server-side grouping option.
func (bp *Blueprint) GroupByKey(key string) bool {
	return bp != nil && bp.groupIndex(key) >= 0
}

// groupIndex returns the index of the grouping option with key, or -1.
func (bp *Blueprint) groupIndex(key string) int {
	return slices.IndexFunc(bp.groups, func(g GroupConfig) bool { return key != "" && g.Key == key })
}

// maxPerPage is the highest page size that a client can ask for.
const maxPerPage = 500

// NormalizePerPage returns the page size for a request. It is not more than the largest option
// of the table, and it is the default of the table when n is not positive.
func (bp *Blueprint) NormalizePerPage(n int) int {
	if n <= 0 {
		return bp.perPage
	}
	return min(n, slices.Max(append([]int{bp.perPage}, bp.perPageOptions...)), maxPerPage)
}

// AggregateRequests collects all column summary aggregate requests defined on this table.
func (bp *Blueprint) AggregateRequests() []data.AggregateRequest {
	var reqs []data.AggregateRequest
	for col := range bp.allColumns() {
		for _, s := range col.summaries {
			for _, fn := range s.aggregateFuncs() {
				reqs = append(reqs, data.AggregateRequest{Column: col.key, Func: fn})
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
		if c != nil {
			b.bp.columns = append(b.bp.columns, c)
		}
	}
	return b
}

func (b *Builder[T]) Filters(filters ...*Filter) *Builder[T] {
	for _, f := range filters {
		if f != nil {
			b.bp.filters = append(b.bp.filters, f)
			b.bp.filterMap[f.key] = f
		}
	}
	return b
}

func (b *Builder[T]) FiltersLayout(layout string) *Builder[T] {
	b.bp.filtersLayout = layout
	return b
}

func (b *Builder[T]) Groups(groups ...GroupConfig) *Builder[T] {
	for _, g := range groups {
		g.Label = cmp.Or(g.Label, naming.HumanizePath(g.Key))
		b.bp.groups = append(b.bp.groups, g)
	}
	return b
}

func (b *Builder[T]) Tabs(tabs ...Tab[T]) *Builder[T] {
	for _, t := range tabs {
		b.bp.tabs = append(b.bp.tabs, wire.TableTab{
			Key:   t.Key,
			Label: cmp.Or(t.Label, naming.Humanize(t.Key, "-_")),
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

// typedRecord returns record as a T when it is a T or a non-nil *T.
func typedRecord[T any](record any) (T, bool) {
	if typed, ok := record.(T); ok {
		return typed, true
	}
	if ptr, ok := record.(*T); ok && ptr != nil {
		return *ptr, true
	}
	var zero T
	return zero, false
}

func (b *Builder[T]) RowActions(fn func(ctx context.Context, record T, key string) []wire.ActionDescriptor) *Builder[T] {
	b.bp.rowActions = func(ctx context.Context, record any, key string) []wire.ActionDescriptor {
		if typed, ok := typedRecord[T](record); ok {
			return fn(ctx, typed, key)
		}
		return nil
	}
	return b
}

// EmptyState configures the heading, description, icon, and call-to-action buttons shown when zero rows match.
func (b *Builder[T]) EmptyState(heading, description, icon string, actions ...wire.ActionDescriptor) *Builder[T] {
	b.bp.emptyState = &wire.TableEmptyState{
		Heading:     heading,
		Description: description,
		Icon:        icon,
		Actions:     slices.Clone(actions),
	}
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
		if typed, ok := typedRecord[T](record); ok {
			return fn(ctx, typed, key)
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
		if typed, ok := typedRecord[T](record); ok {
			return fn(typed)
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
	b.bp.striped = optional.Bool(v)
	return b
}

// DeferFilters defers filter submission until the user explicitly clicks Apply.
func (b *Builder[T]) DeferFilters(v ...bool) *Builder[T] {
	b.bp.deferFilters = optional.Bool(v)
	return b
}

// SelectAllAcrossPages enables selecting all matching records across every page for bulk actions.
func (b *Builder[T]) SelectAllAcrossPages(v ...bool) *Builder[T] {
	b.bp.selectAllAcrossPages = optional.Bool(v)
	return b
}

// DeselectAfterBulk clears row selection checkboxes after a bulk action completes.
func (b *Builder[T]) DeselectAfterBulk(v ...bool) *Builder[T] {
	b.bp.deselectAfterBulk = optional.Bool(v)
	return b
}

// ReorderableColumns allows users to reorder visible table columns in the column manager UI.
func (b *Builder[T]) ReorderableColumns(v ...bool) *Builder[T] {
	b.bp.reorderableColumns = optional.Bool(v)
	return b
}

// EagerLoad appends relationship names to eager load on every paginated query.
func (b *Builder[T]) EagerLoad(relations ...string) *Builder[T] {
	for _, rel := range relations {
		if !slices.Contains(b.bp.eagerLoads, rel) {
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
		b.bp.perPageOptions = slices.Clone(options)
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
	b.bp.persistSession = optional.Bool(enabled)
	return b
}

func (b *Builder[T]) DeferLoading(enabled ...bool) *Builder[T] {
	b.bp.deferLoading = optional.Bool(enabled)
	return b
}

func (b *Builder[T]) CardGrid(span wire.ResponsiveSpan) *Builder[T] {
	b.bp.cardGrid = &span
	return b
}

// Reorderable lets the user drag rows to change their order in column. The rows can move only
// while the table is sorted by column in ascending order. That is the default sort order when
// DefaultSort is not set.
func (b *Builder[T]) Reorderable(column string) *Builder[T] {
	b.bp.reorderable = wire.ReorderConfig{Enabled: true, Column: column}
	return b
}

// Build freezes and returns the immutable Table Blueprint.
func (b *Builder[T]) Build() *Blueprint {
	for col := range b.bp.allColumns() {
		b.bp.columnMap[col.key] = col
	}
	if !slices.Contains(b.bp.perPageOptions, b.bp.perPage) {
		b.bp.perPageOptions = append(b.bp.perPageOptions, b.bp.perPage)
		slices.Sort(b.bp.perPageOptions)
	}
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
	// EvalContext gives the forms in table filters the user, translations, and relationship
	// options of the request. It is optional.
	EvalContext *schema.EvalContext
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
	if bp.GroupByKey(params.GroupBy) {
		groupBy = params.GroupBy
	}
	spec := data.QuerySpec{
		TenantID:      params.TenantID,
		TabKey:        bp.activeTab(params.Tab),
		Search:        strings.TrimSpace(params.Search),
		SearchColumns: bp.SearchableColumns(),
		GroupBy:       groupBy,
		Pagination:    bp.paginationMode,
		Page:          max(params.Page, 1),
		PerPage:       bp.NormalizePerPage(params.PerPage),
		Cursor:        params.Cursor,
		EagerLoads:    bp.EagerLoads(),
	}
	for col := range bp.allColumns() {
		switch agg := col.relAgg; {
		case agg == nil:
		case agg.Func == "count":
			if !slices.Contains(spec.WithCounts, agg.Relation) {
				spec.WithCounts = append(spec.WithCounts, agg.Relation)
			}
		case !slices.Contains(spec.WithAggregates, *agg):
			spec.WithAggregates = append(spec.WithAggregates, *agg)
		}
	}

	if i := bp.groupIndex(groupBy); i >= 0 {
		if column := bp.groups[i].sortColumn(); column != "" {
			spec.Sorts = append(spec.Sorts, data.SortSpec{Column: column, Direction: "asc"})
		}
	}
	activeSort := bp.activeSort(params)
	if activeSort != nil {
		spec.Sorts = append(spec.Sorts, data.SortSpec{Column: activeSort.Column, Direction: activeSort.Direction})
	}

	// The filters have their default values until the request contains filters.
	var indicators []wire.FilterIndicator
	activeFilters := make(map[string]any)
	for _, f := range bp.filters {
		rawVal, exists := params.Filters[f.key]
		if !exists && !params.ExplicitKeys["filters"] {
			rawVal = f.defaultVal
		}
		if rawVal == nil || rawVal == "" {
			continue
		}
		if f.kind == "trashed" {
			if mode := convert.Display(rawVal); mode == "with" || mode == "only" {
				spec.Trashed = mode
				activeFilters[f.key] = mode
				indicators = append(indicators, f.indicate(mode, f.selectionLabel(params.EvalContext, []string{mode}))...)
			}
			continue
		}
		clauses, inds := f.compileAll(params.EvalContext, rawVal)
		if len(clauses) > 0 {
			spec.Filters = append(spec.Filters, clauses...)
			activeFilters[f.key] = rawVal
			indicators = append(indicators, inds...)
		}
	}

	return spec, activeSort, activeFilters, indicators
}

// activeTab returns the key of the tab to show, which is the first tab when the table has no
// tab with key.
func (bp *Blueprint) activeTab(key string) string {
	if len(bp.tabs) == 0 {
		return key
	}
	if slices.ContainsFunc(bp.tabs, func(t wire.TableTab) bool { return t.Key == key }) {
		return key
	}
	return bp.tabs[0].Key
}

// activeSort returns the sort order that the user chose, or else the default. It accepts only
// sortable columns of the table.
func (bp *Blueprint) activeSort(params RequestParams) *wire.SortState {
	if col, ok := bp.ColumnByKey(params.SortColumn); ok && col.sortable {
		return newSortState(col.key, params.SortDirection)
	}
	if bp.defaultSort != nil {
		return newSortState(bp.defaultSort.Column, bp.defaultSort.Direction)
	}
	if bp.reorderable.Enabled && bp.reorderable.Column != "" {
		return newSortState(bp.reorderable.Column, "asc")
	}
	return nil
}

func newSortState(column, direction string) *wire.SortState {
	if strings.EqualFold(direction, "desc") {
		return &wire.SortState{Column: column, Direction: "desc"}
	}
	return &wire.SortState{Column: column, Direction: "asc"}
}

// reorderConfig turns reordering off while the rows are not in the order that it changes.
func (bp *Blueprint) reorderConfig(sort *wire.SortState, groupBy string) wire.ReorderConfig {
	config := bp.reorderable
	config.Enabled = config.Enabled && groupBy == "" && sort != nil &&
		sort.Column == config.Column && sort.Direction == "asc"
	return config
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
		return wire.TablePayload{}, nil, errors.New("filago/table: blueprint is nil")
	}

	// Build server-validated QuerySpec (Security Invariant #5: zero raw client SQL column names).
	spec, activeSort, activeFilters, indicators := bp.BuildQuerySpec(params)

	ec := params.EvalContext
	if ec == nil {
		ec = schema.NewEvalContext(ctx)
		ec.TenantID = params.TenantID
	}

	pageRes, err := repo.Paginate(ctx, spec, bp.AggregateRequests())
	if err != nil {
		return wire.TablePayload{}, nil, fmt.Errorf("filago/table: paginate %q: %w", bp.id, err)
	}

	var group *GroupConfig
	if i := bp.groupIndex(spec.GroupBy); i >= 0 {
		group = &bp.groups[i]
		if group.sortColumn() == "" {
			slices.SortStableFunc(pageRes.Items, func(a, b T) int {
				return cmp.Compare(group.groupOf(a), group.groupOf(b))
			})
		}
	}
	rows := make([]wire.TableRow, len(pageRes.Items))
	for i, item := range pageRes.Items {
		rows[i] = bp.evaluateRow(ec, item, repo.KeyOf(item), group)
		rows[i].Trashed = data.IsRecordTrashed(repo, item)
	}

	var hiddenColumns []string
	columns := columnsToWire(ec, bp.columns, params.HiddenColumns, &hiddenColumns)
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
		HiddenColumns:        hiddenColumns,
		EmptyState:           bp.wireEmptyState(ec),
		CardGrid:             bp.cardGrid,
		Reorderable:          bp.reorderConfig(activeSort, spec.GroupBy),
		Tabs:                 bp.wireTabs(ec, params.TenantID, spec.TabKey),
		Query: wire.TableQueryState{
			Tab:     spec.TabKey,
			Search:  spec.Search,
			Sort:    activeSort,
			Filters: activeFilters,
			GroupBy: spec.GroupBy,
		},
		ActiveIndicators: indicators,
		Columns:          columns,
		FiltersSchema:    bp.wireFilters(ec.WithState(activeFilters)),
		HeaderActions:    translateActions(ec, bp.headerActions),
		BulkActions:      translateActions(ec, bp.bulkActions),
		Rows:             rows,
		Groups:           bp.wireGroups(ec),
		Summaries:        formatSummaries(ec, bp, pageRes.Summaries),
		Pagination: wire.PaginationState{
			Mode:           bp.paginationMode,
			Page:           pageRes.Page,
			PerPage:        pageRes.PerPage,
			PerPageOptions: slices.Clone(bp.perPageOptions),
			Total:          pageRes.Total,
			NextCursor:     pageRes.NextCursor,
		},
	}, pageRes.Items, nil
}

func (bp *Blueprint) evaluateRow(ec *schema.EvalContext, record any, key string, group *GroupConfig) wire.TableRow {
	row := wire.TableRow{Key: key, RecordAction: bp.recordAction, Cells: make(map[string]wire.CellValue, len(bp.columnMap))}
	for col := range bp.allColumns() {
		if !col.isLayout() {
			row.Cells[col.key] = col.evaluateCell(ec, record)
		}
	}
	if group != nil {
		row.Group = group.groupOf(record)
	}
	if bp.rowActions != nil {
		row.Actions = translateActions(ec, bp.rowActions(ec.Ctx, record, key))
	}
	if bp.recordURL != nil {
		row.URL = schema.SafeURL(bp.recordURL(ec.Ctx, record, key))
	}
	if bp.recordClasses != nil {
		row.Classes = bp.recordClasses(ec.Ctx, record, key)
	}
	return row
}

func (bp *Blueprint) wireTabs(ec *schema.EvalContext, tenantID, active string) []wire.TableTab {
	tabs := slices.Clone(bp.tabs)
	for i := range tabs {
		tab := &tabs[i]
		tab.Active = tab.Key == active
		tab.Label = ec.Text(tab.Label)
		if badge, ok := bp.tabBadges[tab.Key]; ok {
			tab.Badge = badge(ec.Ctx, tenantID)
		}
	}
	return tabs
}

func (bp *Blueprint) wireGroups(ec *schema.EvalContext) []wire.TableGroup {
	groups := make([]wire.TableGroup, len(bp.groups))
	for i, g := range bp.groups {
		groups[i] = wire.TableGroup{
			Key:         g.Key,
			Label:       ec.Text(g.Label),
			Description: ec.Text(g.Description),
			Collapsible: g.Collapsible,
		}
	}
	return groups
}

// wireFilters returns the filters of the table. The state of ec holds the active values.
func (bp *Blueprint) wireFilters(ec *schema.EvalContext) *wire.FiltersLayout {
	if len(bp.filters) == 0 {
		return nil
	}
	nodes := make([]wire.SchemaNode, len(bp.filters))
	for i, f := range bp.filters {
		nodes[i] = f.toSchemaNode(ec)
	}
	return &wire.FiltersLayout{Layout: bp.filtersLayout, Nodes: nodes}
}

func (bp *Blueprint) wireEmptyState(ec *schema.EvalContext) *wire.TableEmptyState {
	if bp.emptyState == nil {
		return nil
	}
	return &wire.TableEmptyState{
		Heading:     ec.Text(bp.emptyState.Heading),
		Description: ec.Text(bp.emptyState.Description),
		Icon:        bp.emptyState.Icon,
		Actions:     translateActions(ec, bp.emptyState.Actions),
	}
}

// translateActions returns a copy of actions with their labels in the language of the panel.
func translateActions(ec *schema.EvalContext, actions []wire.ActionDescriptor) []wire.ActionDescriptor {
	out := slices.Clone(actions)
	for i := range out {
		out[i].Label = ec.Text(out[i].Label)
		out[i].Group = translateActions(ec, out[i].Group)
	}
	return out
}
