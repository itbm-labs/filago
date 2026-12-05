# Filago

**FilamentPHP v5-inspired Admin Panels, Unified Schemas, Tables, Lazy Action Stacks, Widgets, Notifications & Multi-Tenancy — built natively for Official Laravel Go (`go.laravel.com`).**

> Filago is under active development. The Go protocol/server engines are substantially implemented; the React runtime and some advanced Filament features are still partial. See [`docs/parity-matrix.md`](docs/parity-matrix.md) for current status.

[![CI](https://github.com/itbm-labs/filago/actions/workflows/ci.yml/badge.svg)](https://github.com/itbm-labs/filago/actions/workflows/ci.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go)](https://go.dev/)
[![Laravel Go](https://img.shields.io/badge/Laravel%20Go-v0.2.0-FF2D20?logo=laravel)](https://pkg.go.dev/go.laravel.com)
[![Wire Protocol](https://img.shields.io/badge/Wire%20Protocol-v1.0-f59e0b)](docs/wire-protocol.md)
[![License: MIT](https://img.shields.io/badge/License-MIT-emerald.svg)](LICENSE)

---

## Why Filago?

Filago brings Filament-style ergonomics to **Official Laravel Go (`go.laravel.com`)**, Inertia v3, Reverb WebSockets, Tailwind CSS v4, and React — architected from day one for Go's concurrency model and strict compile-time safety:

- **Immutable Blueprint AST → Per-Request Evaluation → Wire Protocol v1.0:** Panels, Resources, Schemas, and Tables compile once at `Panel.Boot()` and never mutate during HTTP requests (`go test -race` clean).
- **Generic `Resource[T]` Builders, Non-Generic Runtime:** Author strongly typed `Resource[T]` and `RelationManager[Parent, Child]` structs while mixing heterogeneous resources cleanly via `filago.BindResource(res)`.
- **Security Hardened by Design:** HMAC-SHA256 scoped `ContextSigner` tokens bound to `(PanelID, TenantID, UserID, SessionID)`, server-side AST column/filter allow-lists (zero raw client SQL identifiers), automatic server re-evaluation of visibility/disabled/dehydrated fields on final submit, HTML sanitization for `RichEditor`, and owner-bound two-phase temporary file uploads (`filago-tmp/`).
- **Lazy Stacked Action Modals:** Table rows stay lean—Action modal schemas hydrate lazily via `POST /{panel}/_action/mount` and support nested modal stacks (e.g. `edit` → Select `createOption` → patches parent state & options).
- **Revision-Guarded Reactive Forms (`Live()`):** Monotonic client revision IDs, `AbortController` cancellation, debouncing, delta `state_patch` / `node_patches`, and WCAG ARIA live announcements.
- **First-Class `laravel.Package` Integration:** Mounts routes, Reverb private channels, migrations (`filago_notifications`, `filago_imports`, `filago_exports`), CLI generators (`make:filago-*`), and scheduled `filago:prune-tmp-uploads` in one line.
- **Agent-Ready:** Ships version-matched Markdown documentation in [`docs/`](docs/README.md), [`AGENTS.md`](AGENTS.md), and an agentic AI skill in [`.agents/skills/building-with-filago/`](.agents/skills/building-with-filago/SKILL.md).

---

## Quickstart

### 1. Install Go Module

```bash
go get github.com/itbm-labs/filago
```

Requires **Go 1.27+** and **`go.laravel.com v0.2.0+`**.

### 2. Define a Panel & Resource

```go
package panels

import (
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type Order struct {
	ID         string `json:"id" db:"id"`
	Number     string `json:"number" db:"number"`
	Status     string `json:"status" db:"status"`
	TotalCents int64  `json:"total_cents" db:"total_cents"`
}

type OrderResource struct {
	filago.BaseResource[Order]
	Repo data.Repository[Order]
}

func (r *OrderResource) Slug() string                       { return "orders" }
func (r *OrderResource) Repository() data.Repository[Order] { return r.Repo }

func (r *OrderResource) Form(b *schema.Builder[Order]) *schema.Blueprint {
	return b.Components(
		schema.Section("Order Details",
			schema.TextInput("number").Label("Order #").Required(),
			schema.Select("status").Options(
				wire.SelectOption{Value: "pending", Label: "Pending", Color: "warning"},
				wire.SelectOption{Value: "paid", Label: "Paid", Color: "success"},
			).Required(),
			schema.TextInput("total_cents").Numeric().Required(),
		).ColumnsCount(2),
	).Build()
}

func (r *OrderResource) Table(b *table.Builder[Order]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("number").Label("Order #").Sortable().Searchable().Copyable(),
		table.SelectColumn("status").Label("Status").Sortable(),
		table.TextColumn("total_cents").Money("£", 100).Summarize(table.Sum().Money("£", 100)),
	).Build()
}

func Admin(orders data.Repository[Order]) *filago.Panel {
	return filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Ops").
		DatabaseTransactions().
		Login().
		MFA().
		Resources(filago.BindResource(&OrderResource{Repo: orders}))
}
```

### 3. Register with Laravel Go

```go
// bootstrap/app.go
laravel.Options{
	Packages: []laravel.Package{
		filago.Package(panels.Admin(orderRepo)).
			WithCommands(commands.All()...),
	},
}
```

### 4. Wire the React + Inertia v3 Frontend

```tsx
import '@filago/react/styles.css';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filago = createFilagoReactApp({
  fields: { SignaturePad },
  columns: { SparklineColumn },
  widgets: { LiveMapWidget },
  pages: { CustomAnalyticsPage },
  hooks: { 'panels::topbar.end': EnvironmentBadge },
});
```

---

## Repository & Package Map

### Go Packages (`github.com/itbm-labs/filago`)

| Package | Responsibility |
| :--- | :--- |
| [`filago`](panel.go) | `Panel`, `Resource[T]`, `BindResource`, `RelationManager`, `Cluster`, `Plugin`, `Page`, `DashboardPage`, `TenantProvider`, `RegisterRoutes`, `RegisterChannels`, `Package`, and standalone render helpers. |
| [`filago/wire`](wire/v1.go) | Pure serializable Wire Protocol `v1.0` JSON DTOs shared 1:1 with `@filago/core`. |
| [`filago/security`](security/signer.go) | HMAC-SHA256 `ContextSigner` + RFC 6238 TOTP, numeric email OTP, and SHA-256 recovery code MFA helpers. |
| [`filago/data`](data/repository.go) | `Repository[T]`, `QuerySpec`, `PageResult[T]`, boot-compiled `FieldAccessor[T]`, `MemoryRepository[T]`, and [`data/laravelgo`](data/laravelgo/repository.go) ORM adapter. |
| [`filago/schema`](schema/ast.go) | Immutable AST (`Node`, `ReactiveNode`, `Blueprint`), `EvalContext`, reactive patch engine, all Form Fields, Layouts, Primes, Infolist Entries, validation rules, HTML sanitizer, and two-phase `DiskUploadStager`. |
| [`filago/table`](table/blueprint.go) | Display & inline editable columns, Filters + nested AND/OR `QueryBuilderFilter`, Summarizers, Grouping, ListRecords Tabs, session persistence, and optimistic cell rollback engine. |
| [`filago/action`](action/action.go) | Unified `Action` & `ActionGroup`, lazy `/_action/mount` + `/_action/submit` modal stack, `Halt()`, bulk chunking, and streaming CSV Import/Export with Reverb progress events. |
| [`filago/widget`](widget/widget.go) | `StatsOverviewWidget`, `ChartWidget`, `TableWidget[T]`, `CustomWidget`, `HasFiltersForm`, concurrent `task.Map` runner, and `inertia.Defer` props. |
| [`filago/notify`](notify/notify.go) | Fluent Notification builder, Flash / Database (`filago_notifications`) / Reverb broadcasters, and canonical DB migrations (`filago_notifications`, `filago_imports`, `filago_exports`). |
| [`filago/commands`](commands/commands.go) | All 9 `make:filago-*` CLI generators + `filago:prune-tmp-uploads`. |
| [`filago/filagotest`](filagotest/filagotest.go) | In-memory testing DSL built on `go.laravel.com/laraveltest`. |
| [`examples/commerce`](examples/commerce/README.md) | Multi-tenant commerce panel example with end-to-end `filagotest` suite. |

### Frontend Packages

| Package | Responsibility |
| :--- | :--- |
| [`@filago/core`](packages/core/README.md) | 1:1 Wire Protocol `v1.0` TypeScript types, revision-tracked `SchemaEvaluatorClient`, `ActionStackClient`, `mutateTableCell`, `stageUpload`, and `subscribeFilagoReverb`. |
| [`@filago/react`](packages/react/README.md) | Pre-built Inertia v3 page shells (`Filago/Dashboard`, `Filago/ResourceIndex`, `Filago/ResourceForm`, `Filago/ResourceView`, `Filago/Auth`, `Filago/CustomPage`), `createFilagoReactApp` registry, Tailwind v4 `.fg-*` tokens, dark mode, RTL mirroring, and WCAG focus/ARIA support. |

---

## CLI Commands

Register with `filago.Package(panel).WithCommands(commands.All(stager)...)`:

```bash
laravel make:filago-panel admin
laravel make:filago-resource Order --cluster=commerce
laravel make:filago-page Billing --cluster=settings
laravel make:filago-widget RevenueStats
laravel make:filago-relation OrderItems
laravel make:filago-cluster Settings
laravel make:filago-exporter Order
laravel make:filago-importer Order
laravel make:filago-plugin AuditLog
laravel filago:prune-tmp-uploads --older-than=24h
```

---

## Testing (`filagotest`)

```go
ft := filagotest.New(t, panel).ActingAs(adminUser).Tenant("acme")

idx := ft.VisitResource("orders")
filagotest.AssertTableTotal(t, idx, 1)

bad := ft.StoreResource("orders", map[string]any{"number": ""})
filagotest.AssertValidationError(t, bad, "number")
```

Run the full Go and frontend test suites locally:

```bash
go vet ./...
go test -race -count=1 ./...

npm ci
npm run build
npm run typecheck
npm test
```

---

## Documentation & Agentic AI Support

- Full Markdown guides live in [`docs/`](docs/README.md) and ship inside the Go module so coding agents can read version-matched docs straight off disk (`go list -m -f '{{.Dir}}/docs' github.com/itbm-labs/filago`).
- Repository guidelines and doc-sync rules live in [`AGENTS.md`](AGENTS.md) (mirrored by [`CLAUDE.md`](CLAUDE.md)).
- The reusable agentic AI skill lives in [`.agents/skills/building-with-filago/SKILL.md`](.agents/skills/building-with-filago/SKILL.md).

## Contributing & License

See [CONTRIBUTING.md](CONTRIBUTING.md) and [CHANGELOG.md](CHANGELOG.md). Filago is open-sourced under the [MIT License](LICENSE).