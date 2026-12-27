# Tables & Inline Editing

The `table` package builds immutable `*table.Blueprint` ASTs executed against any `data.Repository[T]` via `table.Execute` or `table.ExecuteWithRecords` (which also returns the loaded `[]T` page records so callers evaluate per-row policies without N+1 queries).

## Display, Layout & Inline Editable Columns (`table/columns.go`)

- **Display Columns:** `TextColumn`, `IconColumn`, `ImageColumn`, `ColorColumn`, `CustomColumn(key, component)`.
  - Modifiers: `.Label(...)`, `.Sortable()`, `.Searchable()`, `.Toggleable()`, `.HiddenByDefault()`, `.Copyable()`, `.Badge()`, `.Color(...)`, `.ColorFn(...)`, `.Icon(...)`, `.IconFn(...)`, `.AlignStart()`, `.AlignCenter()`, `.AlignEnd()`, `.Wrap()`, `.Numeric(decimals)`, `.Money(sym, div)`, `.DateTime(layout)`, `.Since()`, `.Limit(chars)`, `.Words(n)`, `.Weight(w)`, `.Prefix(s)`, `.Suffix(s)`, `.Placeholder(text)`, `.HTML()` (sanitized via `schema.SanitizeHTML`), `.Markdown()`, `.Bulleted()`, `.ListWithLineBreaks()`, `.Separator(sep)`, `.DescriptionFn(...)`, `.DescriptionAbove(...)`, `.DescriptionBelow(...)`, `.TooltipFn(...)`, `.URLFn(...)`, `.OpenURLInNewTab()`, `.Boolean()`, `.FormatStateUsing(...)`, `.Summarize(...)`.
  - Image modifiers: `.Circular()`, `.Square()`, `.Stacked()`, `.Ring(n)`, `.Overlap(n)`, `.LimitImages(n)`, `.Size(px)`, `.Width(w)`, `.Height(h)`, `.DefaultImageURL(url)`, `.Disk(d)` (resolves storage paths through `storage.Disk(d).URL(path)` when relative paths are stored).
  - Relationship aggregates: `.Counts(rel)`, `.Exists(rel)`, `.SumRelation(rel, col)`, `.AvgRelation(rel, col)`, `.MinRelation(rel, col)`, `.MaxRelation(rel, col)` (executed natively via `data/laravelgo` `WithCounts` / `WithAggregates`).
  - The client gets the display text (`formatted`) of each cell. It gets the typed `value` only for inline editable, icon, and custom columns.
  - Automatically detects Go enum values implementing `HasLabel`, `HasColor`, and `HasIcon`.
- **Layout Columns:** `SplitColumns(key, cols...)`, `StackColumns(key, cols...)`, and `PanelColumn(key, cols...)` (with `.FromBreakpoint(bp)`, `.Grow(v...)`, `.Space(n)`, `.Collapsible(v...)`, `.Collapsed(v...)`).
- **Inline Editable Columns:** `SelectColumn`, `ToggleColumn`, `TextInputColumn`, `CheckboxColumn`.
  - Submit changes to `PATCH /{panel}/_table/cell`.
  - Enforce `ResourcePolicy[T].Update`, `.ValidateCell(fn)`, optional `.UpdateCell(fn)`, and tenant/parent foreign-key re-assertion before persistence. The user sees the text of a `ValidateCell` error. For `UpdateCell`, the user sees the text of a `web.Errorf` 4xx error.
  - On `403` or `422`, the server returns `{ "error": "...", "previous_cell": {...} }` so the frontend rolls back optimistic edits cleanly.
  - `TextInputColumn` saves on Enter or when the field loses focus. Escape restores the saved value.

## Filters & Nested QueryBuilder (`table/filters.go`)

- `table.NewFilter(key, compile)` — boolean toggle filter.
- `table.SelectFilter(key, opts...)` — single or `.Multiple()`, `.Searchable()`, `.Placeholder(...)`, `.Default(...)`, `.IndicateUsing(...)`. A `.Default(...)` value applies until the request contains filters, so the user can clear it. A searchable filter with many options searches on the server.
- `table.TernaryFilter(key)` — boolean or `.Nullable()` (`not_null`/`null`) filter with `.TrueLabel(...)`, `.FalseLabel(...)`, `.Placeholder(...)`.
- `table.TrashedFilter()` — soft-delete filter (`""`, `"with"`, `"only"`).
- `table.FormFilter(key, bp, compile)` — custom schema-backed filter embedding any `schema.Blueprint`.
- `table.DateRangeFilter(key, column)` — built-in `FormFilter` with `"from"` and `"until"` `DatePicker` fields. The range includes the whole `"until"` day.
- `table.QueryBuilderFilter(key, rules...)` — nested AND/OR rule groups strictly validated against server-registered `QueryBuilderRule` columns and allowed operators (tampered unknown columns are stripped automatically). Construct typed rules with:
  - `table.TextConstraint(col, label)`
  - `table.NumberConstraint(col, label)`
  - `table.BooleanConstraint(col, label)`
  - `table.DateConstraint(col, label)`
  - `table.SelectConstraint(col, label, opts...)`

Active filters automatically emit removable `wire.FilterIndicator` chips. Configure presentation via `.FiltersLayout("dropdown" | "above_content" | "modal" | "collapsible")` and defer filter application with `.DeferFilters(true)`.

## Summaries, Grouping, Reordering & Table UX (`table/blueprint.go`, `table/session.go`)

- **Summaries (`table/summaries.go`):** Attach `.Summarize(table.Sum().Money("£", 100), table.Average(), table.Count(), table.Range())` to any column. `data/laravelgo` executes aggregates concurrently via `go.laravel.com/task`.
- **Grouping & Eager Loading:** Configure `.Groups(table.GroupConfig{Key: "status", Label: "Status", Description: "...", Collapsible: true})` and `.EagerLoad("customer", "items")`. The table sorts by the group column first. For a group from `ValueOf`, set `SortColumn`. Without it, the table groups only the records of the page.
- **Row Interaction, Columns & Visuals:** `.EmptyState(heading, description, icon, actions...)`, `.EmptyStateActions(actions...)`, `.RecordURL(fn)`, `.RecordAction(name)`, `.RecordClasses(fn)`, `.Striped()`, `.Poll("15s")`, `.CardGrid(wire.ResponsiveSpan{Default: 1, MD: 3})`, `.Reorderable("sort_order")`, and `.ReorderableColumns(true)` (persists user column order client-side per table). A reorderable table sorts by its position column when it has no other default sort. The user needs the `Reorder` permission.
- **Bulk Selection Across Pages:** `.SelectAllAcrossPages()` and `.DeselectAfterBulk()` let bulk actions target every record that matches the active query across all pages, without a limit on the number of records.
- **Pagination & Sorting:** `.PaginationMode("offset" | "cursor")` (numbered page links with ellipsis for offset mode, Next/Previous for cursor mode), `.PerPage(25, 10, 25, 50, 100)` (the default size is always an option; a `per_page` value from the client cannot be higher than the largest option or 500), `.DeferLoading(true)`, and 3-state column sorting (`asc` → `desc` → clear via `onSortClear` with `aria-sort`).
- **Session Persistence (`table/session.go`):** Enable `.PersistSession(true)` to persist `Tab`, `Search`, `SortColumn`/`SortDirection`, `Filters`, `GroupBy`, `PerPage`, and `HiddenColumns` per user/table. `MergeSessionPreferences` merges selectively using `RequestParams.ExplicitKeys` so paginating (`?page=2`) never overwrites saved filters or hidden columns, and `RequestParams.ResetSession` clears saved preferences. An empty value (`?sort=`, `?group_by=`, `?search=`) clears that saved preference. A `table.SessionStore` of your own must also implement `Delete`.
- **React runtime:** `TableRenderer` renders standard tables, `CardGrid` cards, `Split`/`Stack`/`Panel` layout columns, `QueryBuilderInput`, drag-and-drop row reordering, column reordering, collapsible groups, `ActionGroup` dropdowns, bulk select-all across pages, numbered offset pagination, polling, empty state actions, per-row custom classes, and lazy modal action mounting.
