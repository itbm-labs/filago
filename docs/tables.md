# Tables & Inline Editing

The `table` package builds immutable `*table.Blueprint` ASTs executed against any `data.Repository[T]`.

## Display & Inline Editable Columns (`table/columns.go`)

- **Display Columns:** `TextColumn`, `IconColumn`, `ImageColumn`, `ColorColumn`, `CustomColumn(key, component)`.
  - Modifiers: `.Label(...)`, `.Sortable()`, `.Searchable()`, `.Toggleable()`, `.HiddenByDefault()`, `.Copyable()`, `.Badge()`, `.Color(...)`, `.ColorFn(...)`, `.Icon(...)`, `.IconFn(...)`, `.Money(sym, div)`, `.DateTime(layout)`, `.Boolean()`, `.FormatStateUsing(...)`, `.Summarize(...)`.
  - Go string enums exposing `Label()`, `Color()`, `Icon()`, or `Description()` methods render richly when passed through `schema.OptionsFromEnums(...)` (used by `SelectColumn`, `SelectFilter`, and `Select` fields).
- **Inline Editable Columns:** `SelectColumn`, `ToggleColumn`, `TextInputColumn`, `CheckboxColumn`.
  - Submit changes to `PATCH /{panel}/_table/cell`.
  - Enforce `ResourcePolicy[T].Update` and `.ValidateCell(fn)` before persistence.
  - On `403`/`404`/`422`, the server returns `{ "error": "...", "previous_cell": {...} }` so the frontend rolls back optimistic edits cleanly. `previous_cell` is omitted on `404` (record not found) and on `403` unknown/non-editable column guards, where no authoritative old cell exists.

## Filters & Nested QueryBuilder (`table/filters.go`)

- `table.NewFilter(key, compile)` — boolean toggle filter.
- `table.SelectFilter(key, opts...)` — single or `.Multiple()` option filter.
- `table.TernaryFilter(key)` — Yes / No / All boolean filter.
- `table.TrashedFilter()` — soft-delete filter (`without`, `with`, `only`).
- `table.QueryBuilderFilter(key, rules...)` — nested AND/OR rule groups strictly validated against server-registered `QueryBuilderRule` columns and allowed operators (tampered unknown columns are stripped automatically).

Active filters automatically emit removable `wire.FilterIndicator` chips. Configure presentation via `.FiltersLayout("dropdown" | "above_content" | "modal" | "collapsible")`.

## Summaries, Grouping, Reordering & Session Persistence

- **Summaries (`table/summaries.go`):** Attach `.Summarize(table.Sum().Money("£", 100), table.Average(), table.Count(), table.Range())` to any column. `data/laravelgo` executes aggregates concurrently via `go.laravel.com/task`.
- **Grouping:** Configure `.Groups(table.GroupConfig{Key: "status", Label: "Status", Collapsible: true})`.
- **Card Grid & Reordering:** `.CardGrid(wire.ResponsiveSpan{Default: 1, MD: 3})` and `.Reorderable("sort_order")`.
- **Pagination:** `.PaginationMode("offset" | "cursor")`, `.PerPage(25, 10, 25, 50, 100)` (client `per_page` values are clamped to the configured maximum), and `.DeferLoading(true)`.
- **Session Persistence (`table/session.go`):** Enable `.PersistSession(true)` to remember active tab, search, sort, filters, grouping, and per-page preferences. React stores column visibility locally; persist a different default with `.HiddenByDefault()`.
- **React controls:** filters render through `SchemaRenderer`; grouping headers, toggleable column visibility, per-page, offset/cursor navigation, bulk selection, and row/header action mounting are wired through `TableRenderer` and `ResourceIndexPage`.
