# CLI Generators & Testing (`filagotest`)

## CLI Commands (`github.com/itbm-labs/filago/commands`)

Register all Filago commands via `filago.Package(panel).WithCommands(commands.All(stager)...)` or `laravel.Options{Commands: commands.All(stager)}`:

| Command | Description |
| :--- | :--- |
| `make:filago-panel <id>` | Scaffolds a new `*filago.Panel` constructor. |
| `make:filago-resource <Name>` | Scaffolds a generic `Resource[T]` (supports `--model`, `--cluster`). |
| `make:filago-page <Name>` | Scaffolds a custom Inertia `Page` (supports `--cluster`). |
| `make:filago-widget <Name>` | Scaffolds a dashboard/resource `Widget` (supports `--type=stats\|chart\|custom`; another type is an error). |
| `make:filago-relation <Name>` | Scaffolds a typed `RelationManager[Parent, Child]` (`--parent`, `--child`; without a flag, that type becomes a type parameter). |
| `make:filago-cluster <Name>` | Scaffolds a `filago.Cluster`. |
| `make:filago-exporter <Name>` | Scaffolds a streaming CSV/XLSX exporter using `action.ExportCSV` / `action.ExportXLSX`. |
| `make:filago-importer <Name>` | Scaffolds a streaming CSV importer using `action.ImportCSV`. |
| `make:filago-plugin <Name>` | Scaffolds a reusable `filago.Plugin`. |
| `make:filago-user [Name]` | Scaffolds a `filago.PanelUser` struct with a bcrypt-hashing admin seed helper (`--name`, `--email`). |
| `make:filago-theme <panel>` | Scaffolds a custom panel stylesheet importing `@filago/react/theme.css` (`--dir`). |
| `make:filago-form <Name>` | Scaffolds a standalone `schema.Blueprint` form builder (`--model`). |
| `make:filago-table <Name>` | Scaffolds a standalone `table.Blueprint` builder (`--model`). |
| `make:filago-infolist <Name>` | Scaffolds a standalone `schema.Blueprint` infolist builder (`--model`). |
| `filago:prune-tmp-uploads` | Deletes abandoned staged files in `filago-tmp/` older than `--older-than` (default `24h`). |

All Go `make:filago-*` generators support `--dir`, `--package`, `--module`, and `--force` and run `go/format` on generated output (`make:filago-theme` supports `--dir` and `--force`).

## Testing with `filagotest`

`filagotest` wraps `go.laravel.com/laraveltest` so you can test Panels, Auth/Profile/MFA, Resources, Schemas, Wizards, Tables, Relation Managers, Actions, Uploads, and Multi-Tenancy completely in-memory under `go test -race`:

```go
func TestOrdersCRUD(t *testing.T) {
	ft := filagotest.New(t, adminPanel,
		filagotest.WithSQLite(),
		filagotest.WithMigrations(),
	).
		ActingAs(adminUser).
		Tenant("acme")

	// Visit Resource Index, search/filter/sort, and verify visible records & columns
	idx := ft.SearchTable("orders", "INV-")
	filagotest.AssertTableTotal(t, idx, 2)
	filagotest.AssertCanSeeTableRecords(t, idx, "ord_1")
	filagotest.AssertTableColumnVisible(t, idx, "number")

	// Verify server-side validation via Filament-style FillForm
	bad := ft.FillForm("orders", map[string]any{"number": ""})
	filagotest.AssertFormHasErrors(t, bad, "number")

	// Mount & submit a table row action in one call
	submitted := ft.CallTableAction("orders", "refund", "ord_1", map[string]any{
		"reason": "Customer requested",
	})
	out := filagotest.AssertActionOutcome(t, submitted, "close")
	filagotest.AssertNotificationTitle(t, out, "Order refunded")
}
```

### Harness Options & Helpers

- **Options:**
  - `filagotest.WithSQLite()` — configures an isolated in-memory SQLite database with `laraveltest.RefreshDatabase`.
  - `filagotest.WithMigrations()` — registers Filago's built-in migrations (`filago_notifications`, `filago_imports`, `filago_exports`).
  - `filagotest.WithLaravelOptions(opts...)` — forwards options such as `laraveltest.FakeDisk("local")`.
- **Auth & Navigation Helpers:** `ActingAs(user)`, `Guest()`, `Tenant(slug)`, `Login(email, password)`, `Logout()`, `Visit(relPath)`, `VisitProfile()`, `VisitResource(slug)`, `VisitCreate(slug)`, `VisitView(slug, key)`, `VisitEdit(slug, key)`, `GlobalSearch(query)`.
- **Filament-Style DSL Helpers (`filagotest/dsl.go`):** `FillForm(slug, state)`, `FillEditForm(slug, recordKey, state)`, `SearchTable(slug, query)`, `FilterTable(slug, filters)`, `SortTable(slug, column, direction)`, `CallAction(slug, actionName, formData)`, `CallTableAction(slug, actionName, recordKey, formData)`, `CallBulkAction(slug, actionName, keys, formData)`.
- **Low-Level CRUD & Sub-Protocol Helpers:** `StoreResource`, `UpdateResource`, `DeleteResource`, `EvaluateSchema`, `ValidateWizardStep`, `FetchRelationTable(resourceSlug, recordKey, relationKey, extraQuery...)` (automatically mints a valid parent-bound `context_token`), `MutateCell`, `MountAction`, `SubmitAction`, `StageUpload`, `DeleteUpload(token)`, and `Client()`.
- **Assertions & Token Extractors:** `AssertTableTotal`, `AssertValidationError`, `AssertActionOutcome`, `AssertNotificationTitle`, `AssertFormSet`, `AssertFormHasErrors`, `AssertFormHasNoErrors`, `AssertCanSeeTableRecords`, `AssertCanNotSeeTableRecords`, `AssertTableColumnExists`, `AssertTableColumnVisible`, `AssertTableColumnHidden`, `TableToken`, `SchemaToken`.
