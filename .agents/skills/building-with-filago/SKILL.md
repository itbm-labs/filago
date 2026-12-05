---
name: building-with-filago
description: Build, extend, test, and maintain Filago admin panels, generic Resources, unified Schemas/Forms/Infolists, Tables, Lazy Action Stacks, Widgets, Notifications, Multi-Tenancy, Plugins, and @filago/react frontends for Official Laravel Go (go.laravel.com), while keeping docs and Wire Protocol v1.0 strictly synchronized.
---

# Building & Maintaining with Filago

Use this skill whenever you are:
- Scaffolding or modifying a **Filago** (`github.com/itbm-labs/filago`) Panel, Resource, Schema, Infolist, Table, Action, Widget, Notification, RelationManager, Cluster, TenantProvider, or Plugin inside an Official Laravel Go (`go.laravel.com`) application.
- Wiring `@filago/core` or `@filago/react` custom fields, columns, widgets, pages, or Render Hooks.
- Contributing to Filago itself and verifying documentation, Wire Protocol `v1.0` parity, and `-race` tests.

## 1. Locate Version-Matched Docs First (Never Guess APIs)

Filago ships its Markdown guides inside the Go module under `docs/`. Always resolve the exact installed docs path first:

```sh
./.agents/skills/building-with-filago/scripts/docs-path.sh
```

Read the relevant guide before writing code:
- `getting-started.md` — `filago.Panel`, `filago.Package(...)`, `@filago/react` setup
- `architecture.md` — Immutable AST, `data.Repository[T]`, `security.HMACSigner`, MFA
- `wire-protocol.md` — Wire Protocol `v1.0` endpoints, Inertia shared props, Reverb envelopes
- `resources.md` — `Resource[T]`, `BaseResource[T]`, `LifecycleHooks[T]`, `ResourcePolicy[T]`, `RelationManager[Parent, Child]`
- `schemas.md` — Layouts, Form Fields, Infolist Entries, reactive `Live()`, validation, `DiskUploadStager`
- `tables.md` — Display & inline editable columns, Filters, `QueryBuilderFilter`, Summarizers, session persistence
- `actions.md` — Unified `Action`, lazy `/_action/mount` & `/_action/submit`, stacked modals, CSV Import/Export
- `widgets-notifications.md` — `StatsOverview`, `Chart`, `TableWidget`, `CustomWidget`, `notify.LaravelBroadcaster`
- `multi-tenancy-plugins.md` — `TenantProvider`, `Cluster`, `Plugin`, Render Hooks, `createFilagoReactApp`, standalone helpers
- `cli-and-testing.md` — `make:filago-*` commands, `filago:prune-tmp-uploads`, and `filagotest`

For a compact exact-signature lookup, read `references/api-cheatsheet.md`.

## 2. Core Implementation Workflow

1. **Choose or Scaffold the Component:**
   - Prefer `laravel make:filago-*` generators (`make:filago-panel`, `make:filago-resource`, `make:filago-page`, `make:filago-widget`, `make:filago-relation`, `make:filago-cluster`, `make:filago-exporter`, `make:filago-importer`, `make:filago-plugin`) when working in a host Laravel Go app.
2. **Respect Immutability & Concurrency:**
   - Build `*schema.Blueprint`, `*table.Blueprint`, and `*action.Action` trees once at boot time (inside `Form`, `Infolist`, `Table`, `Actions`).
   - NEVER mutate `Panel`, `Blueprint`, `Field`, `Column`, or `Action` structs inside HTTP handlers or reactive closures.
   - Read and mutate per-request form state exclusively through `*schema.EvalContext` (`ec.Get(path)`, `ec.Set(path, val)`, `schema.RecordAs[T](ec)`).
3. **Wire Generic Resources via Type Erasure:**
   - Embed `filago.BaseResource[T]` and wrap with `filago.BindResource(res)` when passing to `panel.Resources(...)`.
   - Wrap `filago.RelationManager[Parent, Child]` with `filago.BindRelationManager(rm)`.
   - Use `data/laravelgo.New[T](cfg)` for SQL databases (or `data.NewMemoryRepository[T]` for custom data sources / unit tests).
4. **Enforce Security Invariants:**
   - Always configure a persistent secret with `panel.ContextSigner(security.MustHMACSigner(secret))` in production (avoid ephemeral keys across multi-instance deployments).
   - Never interpolate client column/filter strings into raw SQL; declare every filterable/sortable column on `table.Blueprint` and `AllowedColumns`.
   - Implement `ResourcePolicy[T]` (or `AbilityPolicy[U, T]`) for non-trivial authorization; rely on `schema.ValidateAndCollectDehydratable` + `FieldAccessor[T].Dehydrate` to strip hidden/disabled fields automatically.
   - Scope `Unique(ignoreRecord, scopedToTenant, fn)` and `TenantProvider` consistently in multi-tenant panels.
5. **Frontend Extensibility (`@filago/react`):**
   - Never fork `@filago/react` to add custom fields, columns, widgets, pages, or Render Hook slots; register them through `createFilagoReactApp({ fields, columns, widgets, pages, hooks })`.
   - Use Tailwind CSS v4 `--fg-*` tokens and `.fg-*` classes so dark mode and `dir="rtl"` work automatically.
6. **Verify Everything with Race Tests:**
   - Write in-memory feature tests using `filagotest.New(t, panel)` covering authorization denials (`401`/`403`), cross-tenant isolation, validation (`422`), reactive `_schema/evaluate`, inline `_table/cell` rollback, and lazy `_action/mount` + `_action/submit`.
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
