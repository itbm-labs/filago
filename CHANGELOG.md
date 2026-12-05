# Changelog

All notable changes to Filago will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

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
