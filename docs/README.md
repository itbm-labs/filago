# Filago Documentation

Welcome to the official **Filago** documentation for Official Laravel Go (`go.laravel.com`).
This `docs/` directory ships directly inside the `github.com/itbm-labs/filago` Go module so developers and AI coding agents always read version-matched guides on disk (`go list -m -f '{{.Dir}}/docs' github.com/itbm-labs/filago`).

## Guides

1. [Getting Started](getting-started.md) — Installing Filago, configuring a `Panel`, wiring `filago.Package(...)`, and setting up `@filago/react` + Tailwind CSS v4.
2. [Architecture & Security](architecture.md) — Immutable Blueprint AST → Per-Request Evaluation → Wire DTO pipeline, generic erasure, `data.Repository[T]`, HMAC `ContextSigner`, and MFA.
3. [Wire Protocol v1.0](wire-protocol.md) — Endpoint map, Inertia shared props, reactive evaluation patches, table payloads, lazy stacked action modals, upload staging, and Reverb event envelopes.
4. [Resources, Policies & Relationships](resources.md) — Generic `Resource[T]`, `LifecycleHooks[T]`, `ResourcePolicy[T]` + `AbilityPolicy`, ListRecords Tabs, `RelationManager[Parent, Child]`, Nested & Singular Resources, and Global Search.
5. [Unified Schemas, Forms & Infolists](schemas.md) — Layouts, Primes, Form Fields, Infolist Entries, reactive `Live()` closures, server-side validation, HTML sanitization, and two-phase uploads.
6. [Tables & Inline Editing](tables.md) — Display & inline editable columns, Filters, nested AND/OR `QueryBuilderFilter`, Summarizers, Grouping, Session Persistence, and rollback behavior.
7. [Actions, Modals & Import/Export](actions.md) — Unified Actions, `ActionGroup`, lazy `/_action/mount` + `/_action/submit`, stacked modals, `Halt()`, bulk chunking, and streaming CSV Import/Export.
8. [Widgets, Dashboards & Notifications](widgets-notifications.md) — Concurrent Widgets (`StatsOverview`, `Chart`, `TableWidget`, `Custom`), `inertia.Defer`, Dashboard Filters, Flash/Database/Reverb Notifications, and migrations.
9. [Multi-Tenancy, Clusters, Plugins & Frontend Extensibility](multi-tenancy-plugins.md) — `TenantProvider`, Clusters, Plugins, Render Hooks, `createFilagoReactApp`, Vite themes, RTL/i18n, and Standalone render helpers.
10. [CLI Generators & Testing (`filagotest`)](cli-and-testing.md) — All `make:filago-*` commands, `filago:prune-tmp-uploads`, and writing race-tested `filagotest` suites.
11. [FilamentPHP v5.x Parity Matrix](parity-matrix.md) — Complete capability mapping between FilamentPHP v5.x and Filago.
