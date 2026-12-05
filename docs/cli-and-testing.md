# CLI Generators & Testing (`filagotest`)

## CLI Commands (`github.com/itbm-labs/filago/commands`)

Register all Filago commands via `filago.Package(panel).WithCommands(commands.All(stager)...)` or `laravel.Options{Commands: commands.All(stager)}`:

| Command | Description |
| :--- | :--- |
| `make:filago-panel <id>` | Scaffolds a new `*filago.Panel` constructor. |
| `make:filago-resource <Name>` | Scaffolds a generic `Resource[T]` (supports `--model`, `--cluster`). |
| `make:filago-page <Name>` | Scaffolds a custom Inertia `Page` (supports `--cluster`). |
| `make:filago-widget <Name>` | Scaffolds a dashboard/resource `Widget` (supports `--type`). |
| `make:filago-relation <Name>` | Scaffolds a typed `RelationManager[Parent, Child]`. |
| `make:filago-cluster <Name>` | Scaffolds a `filago.Cluster`. |
| `make:filago-exporter <Name>` | Scaffolds a streaming CSV exporter using `action.ExportCSV`. |
| `make:filago-importer <Name>` | Scaffolds a streaming CSV importer using `action.ImportCSV`. |
| `make:filago-plugin <Name>` | Scaffolds a reusable `filago.Plugin`. |
| `filago:prune-tmp-uploads` | Deletes abandoned staged files in `filago-tmp/` older than `--older-than` (default `24h`). |

All `make:filago-*` generators support `--dir`, `--package`, `--module`, and `--force` and run `go/format` on generated output.

## Testing with `filagotest`

`filagotest` wraps `go.laravel.com/laraveltest` so you can test Panels, Resources, Schemas, Tables, Actions, Uploads, and Multi-Tenancy completely in-memory under `go test -race`:

```go
func TestOrdersCRUD(t *testing.T) {
	ft := filagotest.New(t, adminPanel).
		ActingAs(adminUser).
		Tenant("acme")

	// Visit Resource Index and verify table totals
	idx := ft.VisitResource("orders")
	filagotest.AssertTableTotal(t, idx, 2)

	// Verify server-side validation
	bad := ft.StoreResource("orders", map[string]any{"number": ""})
	filagotest.AssertValidationError(t, bad, "number")

	// Exercise lazy Action mount + submit
	tok := filagotest.TableToken(t, idx)
	mounted := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   []wire.MountFrame{{Action: "refund", RecordKey: "ord_1"}},
	})
	mounted.AssertOK()
	m := mounted.JSON[wire.ActionMountResponse]()

	submitted := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: m.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "refund", RecordKey: "ord_1"}},
		State:       map[string]any{"reason": "Customer requested"},
	})
	out := filagotest.AssertActionOutcome(t, submitted, "close")
	filagotest.AssertNotificationTitle(t, out, "Order refunded")
}
```

Pass `filagotest.WithMigrations()` and `filagotest.WithLaravelOptions(laraveltest.RefreshDatabase, laraveltest.FakeDisk("local"))` when testing database-backed or file-upload flows.
