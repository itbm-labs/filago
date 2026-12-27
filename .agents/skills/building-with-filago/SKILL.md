---
name: building-with-filago
description: Build, extend, test, and maintain Filago admin panels, generic Resources, unified Schemas/Forms/Infolists, Tables, Lazy Action Stacks, Widgets, Notifications, Multi-Tenancy, Plugins, and @filago/react frontends for Official Laravel Go (go.laravel.com), while keeping docs and Wire Protocol v1.0 strictly synchronized.
---

# Building & Maintaining with Filago

Use this skill whenever you are:
- Scaffolding or modifying a **Filago** (`github.com/itbm-labs/filago`) Panel, AuthProvider, Resource, Schema, Infolist, Table, Action, Widget, Notification, RelationManager, Cluster, TenantProvider, or Plugin inside an Official Laravel Go (`go.laravel.com`) application.
- Wiring `@filago/core` or `@filago/react` custom fields, entries, columns, widgets, pages, icons, router, or Render Hooks.
- Contributing to Filago itself and verifying documentation, Wire Protocol `v1.0` parity, and `-race` tests.

## 1. Locate Version-Matched Docs First (Never Guess APIs)

Filago ships its Markdown guides inside the Go module under `docs/`. Always resolve the exact installed docs path first:

```sh
./.agents/skills/building-with-filago/scripts/docs-path.sh
```

Read the relevant guide before writing code:
- `getting-started.md` — `filago.Panel`, `filago.WithLaravelAuth[U]`, `filago.Package(...)`, `@filago/react` setup
- `architecture.md` — Immutable AST, `data.Repository[T]` / `laravelgo.NewRelated`, `security.HMACSigner`, Auth & MFA
- `wire-protocol.md` — Wire Protocol `v1.0` endpoints, Inertia shared props, Wizard step validation, transfers, Reverb envelopes
- `resources.md` — `Resource[T]`, `BaseResource[T]`, `LifecycleHooks[T]`, `ResourcePolicy[T]`, interactive `RelationManager[Parent, Child]`, `CustomPageBuilder`
- `schemas.md` — Layouts (`FusedGroup`, `Section.Relationship`, `Wizard`), 25 Form Fields (incl. `TableSelect`, `ModalTableSelect`, `CustomField`, `MoneyMask`), Infolist Entries, reactive `Live()` + `../` parent paths, 35 localized validation rules, MIME-sniffed `DiskUploadStager` + `CommitUploads` with rollback
- `tables.md` — Display (`ImageColumn.Disk`), layout (`Split`/`Stack`/`Panel`), relation-aggregate, and inline editable columns, `FormFilter`/`DateRangeFilter`/`QueryBuilderFilter`, `EmptyStateActions`, `RecordClasses`, `ReorderableColumns`, Summarizers, selective session persistence
- `actions.md` — Unified `Action`, lazy `/_action/mount` & `/_action/submit`, stacked modals, `SubmitWithOptions` (bulk key validation), bulk `SelectAll`, queued & streaming CSV + pure-Go XLSX `ExportCSV`/`ExportXLSX`/`ExportJob`/`ImportJob`
- `widgets-notifications.md` — `StatsOverview`, `Chart` (with hover tooltips), `TableWidget`, `CustomWidget`, `DashboardPage.WithCanAccess`, `BuildInertiaProps`, `notify.LaravelBroadcaster`
- `multi-tenancy-plugins.md` — `TenantProvider` (`SubdomainTenantProvider`, `TenantRegistrar`, `TenantProfileProvider`, `TenantBillingProvider`), `Cluster`, `Plugin`, 9 Render Hook slots, `createFilagoReactApp`, `@filago/react/theme.css`, standalone helpers
- `cli-and-testing.md` — all 14 `make:filago-*` commands, `filago:prune-tmp-uploads`, and the Filament-style `filagotest` DSL (`FillForm`, `SearchTable`, `FilterTable`, `SortTable`, `CallAction`, `CallTableAction`, `CallBulkAction`, `AssertFormSet`, `AssertCanSeeTableRecords`, `AssertTableColumnVisible`, etc.)

For a compact exact-signature lookup, read `references/api-cheatsheet.md`.

## 2. Core Implementation Workflow

1. **Choose or Scaffold the Component:**
   - Prefer `laravel make:filago-*` generators (`make:filago-panel`, `make:filago-resource`, `make:filago-page`, `make:filago-widget`, `make:filago-relation`, `make:filago-cluster`, `make:filago-exporter`, `make:filago-importer`, `make:filago-plugin`, `make:filago-user`, `make:filago-theme`, `make:filago-form`, `make:filago-table`, `make:filago-infolist`) when working in a host Laravel Go app.
2. **Respect Immutability & Concurrency:**
   - Build `*schema.Blueprint`, `*table.Blueprint`, and `*action.Action` trees once at boot time (inside `Form`, `Infolist`, `Table`, `Actions`).
   - NEVER mutate `Panel`, `Blueprint`, `Field`, `Column`, or `Action` structs inside HTTP handlers or reactive closures.
   - Read and mutate per-request form state exclusively through `*schema.EvalContext` (`ec.Get(path)`, `ec.Set(path, val)`, `../` parent paths via `ec.Parent`, `ec.T(...)`, `schema.RecordAs[T](ec)`).
3. **Wire Native Auth, Generic Resources & Relations:**
   - Attach integrated Laravel Go auth + TOTP QR/Email OTP MFA via `filago.WithLaravelAuth[User](panel, cfg...)` (or custom `AuthProvider` / `EmailOTPProvider` via `panel.WithAuthProvider(...)`).
   - Append `auth.Session[models.User]{}` and `inertia.Middleware{}` to the `web` middleware group in `bootstrap/app.go`. Without `auth.Session`, sign-in fails with status 500.
   - Supply a `filago.MFAStore` that uses the database when the panel has `MFA()`.
   - Return `web.Errorf(4xx, "…")` for errors that the user must see. All other errors give a general message and go to the error log.
   - Enable `panel.StrictAuthorization(true)` in production so resources without an explicit `Policy()` default to `filago.DenyAllPolicy[T]{}`.
   - Embed `filago.BaseResource[T]` and wrap with `filago.BindResource(res)` when passing to `panel.Resources(...)`.
   - Wrap interactive `filago.RelationManager[Parent, Child]` with `filago.BindRelationManager(rm)` and back SQL relations with `data/laravelgo.NewRelated[Parent, Child](cfg)` (calling `.ForParent(parent)` per request).
   - Use `data/laravelgo.New[T](cfg)` for SQL databases (always populating `AllowedColumns`, plus `laravelgo.UniqueCheck[T]` / `laravelgo.ExistsCheck[T]` for validation) or `data.NewMemoryRepository[T]` for custom data sources / unit tests.
   - Register custom form/action pages with `filago.NewPage(slug, title).WithSchema(bp).OnSubmit(fn).WithActions(...)` and queue-backed CSV/XLSX handlers with `action.RegisterExportJobHandler` / `action.RegisterImportJobHandler` (`action.Jobs()` is registered automatically by `filago.Package`).
4. **Enforce Security Invariants:**
   - Always configure a persistent secret with `panel.ContextSigner(security.MustHMACSigner(secret))` (or `FILAGO_SIGNING_KEY`) in production.
   - Never interpolate client column/filter strings into raw SQL; declare every filterable/sortable column on `table.Blueprint` and `AllowedColumns` (empty `AllowedColumns` fails closed).
   - Implement `ResourcePolicy[T]` (or `AbilityPolicy[U, T]`) for non-trivial authorization; rely on `schema.ValidateAndCollectDehydratable` + `FieldAccessor[T].Dehydrate` to strip hidden/disabled/non-dehydrated fields and validate choice option allow-lists automatically.
   - Scope `Unique(ignoreRecord, scopedToTenant, fn)` / `Exists(scopedToTenant, fn)` and `TenantProvider` consistently in multi-tenant panels.
   - Rely on `DiskUploadStager` MIME sniffing + `UploadInspector` per-field validation, `schema.CommitUploads` with `Finish()` / `Rollback()`, and sandboxed previews.
5. **Frontend Extensibility (`@filago/react`):**
   - Never fork `@filago/react` to add custom fields, entries, columns, widgets, pages, icons, or Render Hook slots; register them through `createFilagoReactApp({ fields, entries, columns, widgets, pages, icons, hooks, router })`.
   - Use `useFilagoRouter()` for SPA navigation, `<FilagoIcon />` for geometric/custom icons, `sanitizeHtml` / `safeExtraAttributes` for untrusted markup/attributes, and `@filago/react/theme.css` + `@filago/react/styles.css` (`--fg-*` tokens and `.fg-*` classes) so dynamic 50–950 `panel.colors`, dark mode, i18n translations, and `dir="rtl"` work automatically.
6. **Verify Everything with Race Tests:**
   - Write in-memory feature tests using `filagotest.New(t, panel, filagotest.WithSQLite(), filagotest.WithMigrations())` with the Filament-style DSL (`FillForm`, `SearchTable`, `FilterTable`, `SortTable`, `CallAction`, `CallTableAction`, `CallBulkAction`, `AssertFormSet`, `AssertCanSeeTableRecords`, `AssertTableColumnVisible`) covering auth/MFA, authorization denials (`401`/`403`), cross-tenant isolation, validation (`422`), reactive `_schema/evaluate`, Wizard `_schema/validate-step`, signed relation tables (`FetchRelationTable`), inline `_table/cell` rollback, upload staging/deletion, and lazy `_action/mount` + `_action/submit`.
   - Always run:
     ```sh
     go vet ./...
     go test -race -count=1 ./...
     ```
     and for frontend workspaces:
     ```sh
     npm run build && npm run typecheck && npm test
     ```

## 3. Keeping Docs, Wire Types & This Skill Updated

When modifying Filago itself, consult `AGENTS.md` and `references/doc-sync-checklist.md` before finishing:
- Keep `wire/v1.go` and `packages/core/src/wire.ts` strictly 1:1.
- Update the matching guide in `docs/`, `README.md`, `CHANGELOG.md`, and `references/api-cheatsheet.md` in the same commit as the code change.
- Verify every code example in docs references real exported Go/TypeScript symbols.
