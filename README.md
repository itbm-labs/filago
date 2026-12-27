# Filago

**FilamentPHP v5-inspired Admin Panels, Unified Schemas, Tables, Lazy Action Stacks, Widgets, Notifications & Multi-Tenancy — built natively for Official Laravel Go (`go.laravel.com`).**

> Core FilamentPHP v5.x panel, auth/MFA, multi-tenancy, resource/relation, unified schema, table, action, widget, notification, CLI, testing, and `@filago/react` runtime capabilities are implemented and race-tested. See [`docs/capabilities.md`](docs/capabilities.md) for the full capability breakdown.

[![CI](https://github.com/itbm-labs/filago/actions/workflows/ci.yml/badge.svg)](https://github.com/itbm-labs/filago/actions/workflows/ci.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go)](https://go.dev/)
[![Laravel Go](https://img.shields.io/badge/Laravel%20Go-v0.2.0-FF2D20?logo=laravel)](https://pkg.go.dev/go.laravel.com)
[![Wire Protocol](https://img.shields.io/badge/Wire%20Protocol-v1.0-f59e0b)](docs/wire-protocol.md)
[![License: MIT](https://img.shields.io/badge/License-MIT-emerald.svg)](LICENSE)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/dashboard-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/dashboard-light.png" />
    <img src="docs/assets/dashboard-light.png" alt="Filago Admin Panel Dashboard — KPI sparklines, SVG charts, multi-tenant switcher, global search, and notifications" width="100%" />
  </picture>
</p>

---

## Why Filago?

Filago brings Filament-style ergonomics to **Official Laravel Go (`go.laravel.com`)**, Inertia v3, Reverb WebSockets, Tailwind CSS v4, and React — architected from day one for Go's concurrency model and strict compile-time safety:

- **Immutable Blueprint AST → Per-Request Evaluation → Wire Protocol v1.0:** Panels, Resources, Schemas, and Tables compile once at `Panel.Boot()` and never mutate during HTTP requests (`go test -race` clean).
- **Generic `Resource[T]` Builders, Non-Generic Runtime:** Author strongly typed `Resource[T]` and interactive `RelationManager[Parent, Child]` structs (backed by `data/laravelgo.New[T]` & `laravelgo.NewRelated[Parent, Child]`) while mixing heterogeneous resources cleanly via `filago.BindResource(res)`.
- **Integrated Auth, MFA & Multi-Tenancy:** Drop-in `filago.WithLaravelAuth[U]` for login, registration, password reset, email verification, user profile, rate-limited TOTP MFA + recovery codes, and full tenancy flows (path-slug & `SubdomainTenantProvider`, `TenantRegistrar`, `TenantProfileProvider`, and `TenantBillingProvider`).
- **Security Hardened by Design:** HMAC-SHA256 scoped `ContextSigner` tokens bound to `(PanelID, TenantID, UserID, SessionID)`, server-side AST column/filter allow-lists (zero raw client SQL identifiers), automatic server re-evaluation of visibility/disabled/dehydrated fields on final submit, HTML sanitization for `RichEditor`, and MIME-sniffed owner-bound two-phase temporary file uploads (`filago-tmp/`).
- **Lazy Stacked Action Modals:** Table rows stay lean—Action modal schemas hydrate lazily via `POST /{panel}/_action/mount` and support reactive nested modal stacks (e.g. `edit` → Select `createOption` → patches parent state & options), password confirmation, bulk select-all across pages, and queued CSV Import/Export jobs.
- **Revision-Guarded Reactive Forms (`Live()`):** Monotonic client revision IDs, `AbortController` cancellation, debouncing, `EvalContext.Parent` (`../` relative paths), server-validated `Wizard` steps, delta `state_patch` / `node_patches`, and WCAG ARIA live announcements.
- **First-Class `laravel.Package` Integration:** Mounts routes, Reverb private channels, migrations (`filago_notifications`, `filago_imports`, `filago_exports`), queue jobs (`action.Jobs()`), CLI generators (`make:filago-*`), and scheduled `filago:prune-tmp-uploads` in one line.
- **Agent-Ready:** Ships version-matched Markdown documentation in [`docs/`](docs/README.md), [`AGENTS.md`](AGENTS.md), and an agentic AI skill in [`.agents/skills/building-with-filago/`](.agents/skills/building-with-filago/SKILL.md).

---

## Walkthrough & Screenshots

### Interactive Walkthrough

![Filago end-to-end walkthrough](docs/assets/walkthrough.gif)

*Captured live against Official Laravel Go + `@filago/react`: interactive SVG chart tooltips → Global Search (`⌘K`) → Orders table tabs & inline `ToggleColumn` mutation → lazy `/_action/mount` Refund modal & toast notification → Infolist & `Line Items` RelationManager → reactive `Live()` form evaluation (`/_schema/evaluate`) → Dark Mode & Database Notification Drawer.*

> Prefer scrubbable playback controls? Download or view the full 1280×720 HD video at [`docs/assets/walkthrough.mp4`](docs/assets/walkthrough.mp4).

### Screenshots

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/dashboard-light.png"><img src="docs/assets/dashboard-light.png" alt="Filago Dashboard in Light Mode" width="100%" /></a><br />
      <strong>Dashboard (Light Mode)</strong> — Concurrent <code>StatsOverview</code> KPI sparklines, <code>area</code> &amp; <code>doughnut</code> SVG charts, multi-tenant workspace switcher, Render Hook badge, and unread notification bell.
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/dashboard-dark.png"><img src="docs/assets/dashboard-dark.png" alt="Filago Dashboard in Dark Mode" width="100%" /></a><br />
      <strong>Dashboard (Dark Mode)</strong> — Built-in system/light/dark theme switching powered by <code>--fg-*</code> CSS custom properties and <code>color-scheme: dark</code>.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/orders-table.png"><img src="docs/assets/orders-table.png" alt="Orders Resource Table with Tabs, Inline Editing, and Summarizers" width="100%" /></a><br />
      <strong>Data Table, Tabs &amp; Inline Editing</strong> — Dynamic <code>ListRecords</code> tabs, search &amp; filters, inline <code>SelectColumn</code> and <code>ToggleColumn</code> mutations, semantic badges, footer summarisers, and numbered pagination.
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/action-modal.png"><img src="docs/assets/action-modal.png" alt="Lazy Action Modal for Issuing Refunds" width="100%" /></a><br />
      <strong>Lazy Action Modal</strong> — Focus-trapped modal schema hydrated on demand via <code>POST /{panel}/_action/mount</code> and executed via <code>/_action/submit</code> with live toast notifications.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/order-form.png"><img src="docs/assets/order-form.png" alt="Reactive Order Form with Live Evaluation and RichEditor" width="100%" /></a><br />
      <strong>Reactive <code>Live()</code> Form</strong> — Multi-column <code>Section</code> layouts, <code>ToggleButtons</code>, <code>DatePicker</code>, <code>TagsInput</code>, WYSIWYG <code>RichEditor</code>, and server-side <code>Live()</code> evaluation dynamically revealing and populating <code>VAT Number</code>.
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/order-view.png"><img src="docs/assets/order-view.png" alt="Order Infolist and Line Items Relation Manager" width="100%" /></a><br />
      <strong>Infolist &amp; Relation Manager</strong> — Read-only <code>Order Summary</code> Infolist entries (copyable, badge, formatted currency, boolean icons), record sub-navigation, and an embedded <code>Line Items</code> <code>RelationManager</code> table.
    </td>
  </tr>
</table>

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
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Ops").
		DatabaseTransactions().
		DatabaseNotifications(true, "30s").
		Login().
		Profile().
		Resources(filago.BindResource(&OrderResource{Repo: orders}))
	// User is the user model of your application. It implements filago.PanelUser.
	return filago.WithLaravelAuth[models.User](panel)
}
```

### 3. Register with Laravel Go

```go
// bootstrap/app.go
laravel.Options{
	Middleware: func(m *laravel.Middleware, _ *config.Config) {
		// Sign-in needs the session user. The pages need Inertia.
		m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{})
	},
	Packages: []laravel.Package{
		filago.Package(panels.Admin(orderRepo)).
			WithCommands(commands.All()...),
	},
}
```

### 4. Wire the React + Inertia v3 Frontend

```tsx
import '@filago/react/styles.css';
import { router } from '@inertiajs/react';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filago = createFilagoReactApp({
  fields: { SignaturePad },
  entries: { MapEntry },
  columns: { SparklineColumn },
  widgets: { LiveMapWidget },
  pages: { CustomAnalyticsPage },
  icons: { 'brand-mark': BrandMarkIcon },
  hooks: { EnvironmentBadge }, // component name (server-side RenderHook) or slot name
  router,
});
```

---

## Repository & Package Map

### Go Packages (`github.com/itbm-labs/filago`)

| Package | Responsibility |
| :--- | :--- |
| [`filago`](panel.go) | `Panel` (branding, layout toggles, `StrictAuthorization`, `Translator`/`MapTranslator` i18n), `AuthProvider` / `EmailOTPProvider` / `WithLaravelAuth[U]`, `Resource[T]`, `DenyAllPolicy[T]`, `BindResource`, interactive `RelationManager[Parent, Child]`, `Cluster`, `Plugin`, `CustomPageBuilder`, `DashboardPage`, `TenantProvider` (`SubdomainTenantProvider`, `TenantRegistrar`, `TenantProfileProvider`, `TenantBillingProvider`), `RegisterRoutes`, `RegisterChannels`, `Package`, and standalone render helpers. |
| [`filago/wire`](wire/v1.go) | Pure serializable Wire Protocol `v1.0` JSON DTOs shared 1:1 with `@filago/core`. |
| [`filago/security`](security/signer.go) | HMAC-SHA256 `ContextSigner` + RFC 6238 TOTP (with replay-safe step tracking), pure-Go ISO/IEC 18004 QR SVG (`GenerateQRCodeSVG`), unbiased numeric email OTP, and SHA-256 recovery code MFA helpers. |
| [`filago/data`](data/repository.go) | `Repository[T]`, `TrashedFinder[T]`, `PivotRepository[Parent, Child]`, `AssociateRepository[Parent, Child]`, `QuerySpec`, `RelationAggregate`, boot-compiled `FieldAccessor[T]`, `MemoryRepository[T]`, and [`data/laravelgo`](data/laravelgo/repository.go) ORM & [`NewRelated`](data/laravelgo/relations.go) / `UniqueCheck` / `ExistsCheck` adapters with fail-closed column allow-lists and escaped LIKE search. |
| [`filago/schema`](schema/ast.go) | Immutable AST (`Node`, `ReactiveNode`, `Blueprint`), `EvalContext` (with `Parent` `../` paths, `Translate`, and `LoadRelationshipOptions`), reactive patch engine, 25 Form Fields (including `TableSelect`, `ModalTableSelect`, `CustomField`/`ViewField`, `MoneyMask`, `Autosize`), Layouts (`FusedGroup`, `Section.Relationship`, server-validated `Wizard`), Primes, Infolist Entries (`RepeatableEntry`, `ViewEntry`), 35 localized validation rules, HTML sanitizer, and MIME-sniffed two-phase `DiskUploadStager` + `CommitUploads` with rollback. |
| [`filago/table`](table/blueprint.go) | Display (`ImageColumn.Disk` URL resolution), layout (`SplitColumns`/`StackColumns`/`PanelColumn`), relation-aggregate, and inline editable columns, Filters (`FormFilter`, `DateRangeFilter`, typed `QueryBuilderFilter`), Summarizers, Grouping, ListRecords Tabs, `EmptyStateActions`, `RecordClasses`, `ReorderableColumns`, selective session persistence (`HiddenColumns` + `ResetSession`), `ExecuteWithRecords`, and optimistic cell rollback engine. |
| [`filago/action`](action/action.go) | Unified `Action` & `ActionGroup`, lazy `/_action/mount` + `/_action/submit` modal stack, `SubmitWithOptions` (bulk key authorization + `SelectAll` resolution), `Halt()`, fail-closed password confirmation, bulk chunking (`BulkRestoreAction`, `BulkForceDeleteAction`, `DetachBulkAction`, `DissociateBulkAction`), streaming & queued CSV + pure-Go OOXML XLSX Import/Export (`ExportCSV`, `ExportXLSX`, `WriteXLSX`, `ExportActionWithFormat`, `ExportJob`/`ImportJob`, `filago_exports`/`filago_imports`, `SampleCSV`, `WriteFailedRowsCSV`). |
| [`filago/widget`](widget/widget.go) | `StatsOverviewWidget`, `ChartWidget`, `TableWidget[T]`, `CustomWidget`, `HasFiltersForm`, concurrent `task.Map` runner, and `BuildInertiaProps` (`inertia.Defer` + `inertia.LiveOn`). |
| [`filago/notify`](notify/notify.go) | Fluent Notification builder, multi-flash / Database (`filago_notifications` with `CountUnread`, `DeleteDatabase`, `ClearDatabase`) / Reverb broadcasters, and canonical DB migrations (`filago_notifications`, `filago_imports`, `filago_exports`). |
| [`filago/commands`](commands/commands.go) | All 14 `make:filago-*` CLI generators + `filago:prune-tmp-uploads`. |
| [`filago/filagotest`](filagotest/filagotest.go) | In-memory Filament-style testing DSL (`WithSQLite`, `FillForm`, `SearchTable`, `FilterTable`, `SortTable`, `CallAction`, `CallTableAction`, `CallBulkAction`, `AssertFormSet`, `AssertCanSeeTableRecords`, `AssertTableColumnVisible`, `Login`/`Logout`, `VisitProfile`, `ValidateWizardStep`, `FetchRelationTable`, `DeleteUpload`) built on `go.laravel.com/laraveltest`. |
| [`examples/commerce`](examples/commerce/README.md) | Single-tenant & multi-tenant (`NewMultiTenantAdminPanel`) commerce panel example with end-to-end `filagotest` isolation suite. |

### Frontend Packages

| Package | Responsibility |
| :--- | :--- |
| [`@filago/core`](packages/core/README.md) | 1:1 Wire Protocol `v1.0` TypeScript types, `FilagoRouter`/`createDefaultRouter`, revision-tracked `SchemaEvaluatorClient` + `validateWizardStep`, `ActionStackClient` (`patchLayer`), `mutateTableCell`, `reorderTableRows`, `stageUpload`/`deleteStagedUpload`, `subscribeFilagoReverb`/`subscribeChannelEvents`, and safe non-JSON HTTP error parsing. |
| [`@filago/react`](packages/react/README.md) | All 8 built-in Inertia v3 page shells (`Filago/Dashboard`, `Filago/ResourceIndex`, `Filago/ResourceForm`, `Filago/ResourceView`, `Filago/Auth` with MFA enrolment & Email OTP, `Filago/Profile` with QR SVG, `Filago/TenantForm`, `Filago/CustomPage`), `createFilagoReactApp` registry, `FilagoIcon`, `useFilagoRouter`, `useTranslate`, `TableRenderer`, `SchemaRenderer`, `QueryBuilderInput`, defence-in-depth `sanitizeHtml`/`safeExtraAttributes`, WCAG focus-trapped modals/drawers, dynamic 50–950 `panel.colors`, Tailwind CSS v4 `@filago/react/theme.css` + standalone `@filago/react/styles.css`, dark mode, mobile drawer, global toasts, interactive SVG charts with tooltips, numbered pagination, column reordering, and RTL/i18n support. |

---

## CLI Commands

Register with `filago.Package(panel).WithCommands(commands.All(stager)...)`:

```bash
laravel make:filago-panel admin --user=models.User
laravel make:filago-resource Order --model=models.Order --cluster=commerce
laravel make:filago-page Billing --cluster=settings
laravel make:filago-widget RevenueStats
laravel make:filago-relation OrderItems
laravel make:filago-cluster Settings
laravel make:filago-exporter Order
laravel make:filago-importer Order
laravel make:filago-plugin AuditLog
laravel make:filago-user User --email=admin@example.com
laravel make:filago-theme admin
laravel make:filago-form OrderForm
laravel make:filago-table OrdersTable
laravel make:filago-infolist OrderInfolist
laravel filago:prune-tmp-uploads --older-than=24h
```

---

## Testing (`filagotest`)

```go
ft := filagotest.New(t, panel, filagotest.WithSQLite(), filagotest.WithMigrations()).
	ActingAs(adminUser).
	Tenant("acme")

idx := ft.SearchTable("orders", "INV-")
filagotest.AssertTableTotal(t, idx, 1)
filagotest.AssertCanSeeTableRecords(t, idx, "ord_1")

bad := ft.FillForm("orders", map[string]any{"number": ""})
filagotest.AssertFormHasErrors(t, bad, "number")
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