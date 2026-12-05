# Changelog

All notable changes to Filago will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed
- **Wire Protocol `v1.0`:** `TableCellMutationError.previous_cell` is now `omitempty` / optional in TypeScript. It is omitted on `404` (record not found) and on `403` unknown/non-editable column guards, where no authoritative old cell exists — aligning the wire contract with the server's actual behavior and preventing cell data exfiltration via column probing. `wire/v1.go`, `@filago/core` `wire.ts`/`tableClient.ts`, `docs/wire-protocol.md`, and `docs/tables.md` updated in lockstep.
- **Resource forms now submit working JSON** with PUT/POST method support, CSRF headers, 422 field-error mapping, create/edit redirects, and server-side upload commit-on-save.
- **Reactive `Live()` fields are wired into the form runtime** via `SchemaEvaluatorClient`; `state_patch`, `node_patches`, and ARIA announcements are applied in place.
- **Resource tables now expose and mount real actions** (view/edit/delete plus registry actions), inline cell mutations with rollback, search/sort/tab/page/filter navigation, column visibility, grouping headers, per-page and cursor controls.
- **FileUpload is functional end-to-end:** the React picker stages files through `/_uploads/stage`, and resource Store/Update/ActionSubmit commit staged tokens to their configured disk/directory before dehydration.
- **Repeaters and Builders use real nested state:** `items.{uuid}.field` evaluation, validation, sanitization, and map-to-slice dehydration are implemented, with add/remove/reorder UI.
- **Nested resources are parent-scoped:** child index/CRUD queries are filtered by `ParentForeignKey`, parent authorization runs before child handlers, and generated create/view/redirect/search URLs include the active parent.
- **Cluster navigation no longer 404s:** cluster URLs redirect to the first authorized cluster item.
- **Flash notifications reach the shared `filago` prop**, and the notification drawer fetches `/_notifications` and marks notifications read.
- **Deferred dashboard widgets are collected from `widget_*` props**, and chart widgets render bars/legends instead of raw text.
- **Action security hardened:** hidden actions cannot mount/submit, action tokens cannot be replayed across records, cell/reorder tokens must be table-scoped, and `group_by`/per-page values are AST-validated/clamped.
- **Upload stagers reject empty HMAC secrets**, and panel signers can be supplied via `FILAGO_SIGNING_KEY` for stable multi-instance tokens.
- **Clean-install frontend verification fixed:** `npm run typecheck` and `npm test` build `@filago/core` first.
- **`make:filago-widget --type=chart|custom` now honors its flag.**

### Changed
- `Action` now has a `Target` (`AsRow`/`AsHeader`/`AsBulk`) so registered actions are automatically surfaced in the correct table location.
- `data.QuerySpec` now carries `Pagination`; the Laravel Go adapter implements real cursor pagination and a count query for cursor totals.
- `Panel` now emits breadcrumbs derived from the active resource/page.

## [0.1.0] - 2026-12-04

### Added
- **Wire Protocol v1.0 (`wire`, `@filago/core`):** Complete Go ↔ TypeScript JSON contract covering Inertia shared props, reactive schema evaluation patches, table payloads, optimistic inline cell mutations, lazy stacked action modals, upload staging, widgets, notifications, and Reverb real-time envelopes.
- **Security & MFA (`security`):** Constant-time HMAC-SHA256 `ContextSigner` binding `(PanelID, TenantID, UserID, SessionID)` plus RFC 6238 TOTP, numeric email OTP, and SHA-256 recovery code helpers.
- **Data Layer (`data`, `data/laravelgo`):** Generic `Repository[T]`, boot-compiled dot-path `FieldAccessor[T]` with `allowedPaths` dehydration stripping, thread-safe `MemoryRepository[T]`, and official `go.laravel.com/model` adapter with concurrent `go.laravel.com/task` summaries.
- **Unified Schema Engine (`schema`):** Immutable AST (`Blueprint`, `Node`, `ReactiveNode`), per-request `EvalContext`, reactive delta patch evaluator with WCAG ARIA live announcements, all Filament v5 Form Fields, Layouts, Primes, and Infolist Entries, tenant-scoped validation rules, strict HTML sanitizer (`golang.org/x/net/html`), and two-phase owner-bound `DiskUploadStager`.
- **Tables (`table`):** Display & inline editable columns, Filters + nested AND/OR `QueryBuilderFilter`, Summarizers (`Sum`, `Average`, `Count`, `Range`), Grouping, ListRecords Tabs, session preference persistence, and optimistic cell mutation rollback.
- **Actions (`action`):** Unified `Action` & `ActionGroup`, lazy `/_action/mount` & `/_action/submit` stacked modal engine, `Halt()`, bulk chunking, and streaming CSV Import/Export with Reverb `JobProgressEvent` reporting.
- **Widgets & Notifications (`widget`, `notify`):** Concurrent `StatsOverviewWidget`, `ChartWidget`, `TableWidget[T]`, `CustomWidget`, `inertia.Defer` props, Flash/Database/Reverb notifications, and canonical DB migrations (`filago_notifications`, `filago_imports`, `filago_exports`).
- **Panels, Resources, Multi-Tenancy & Plugins (`filago`):** Immutable-after-`Boot()` `Panel`, generic `Resource[T]`, `LifecycleHooks[T]`, `ResourcePolicy[T]` + `AbilityPolicy`, `RelationManager[Parent, Child]`, `Cluster`, `Plugin`, `TenantProvider`, concurrent Global Search (`Cmd+K`), Reverb channel authorizers, standalone render helpers, and `filago.Package(...)` for `go.laravel.com`.
- **CLI & Testing (`commands`, `filagotest`):** All 9 `make:filago-*` CLI generators, `filago:prune-tmp-uploads`, and the `filagotest` testing DSL.
- **React UI Runtime (`@filago/react`):** Pre-built Inertia v3 page shells, `createFilagoReactApp` extensibility registry, Tailwind CSS v4 `.fg-*` design tokens, dark mode, RTL mirroring, and accessible modal/search/drawer shells.
- **Example, Docs & Agentic AI Tooling:** `examples/commerce`, full `docs/` suite, `AGENTS.md`, `CLAUDE.md`, and `.agents/skills/building-with-filago/`.
