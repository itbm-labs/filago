# AGENTS.md — Filago Engineering & Documentation Contract

This file instructs AI coding agents and human contributors working in the **Filago** (`github.com/itbm-labs/filago`) repository. Follow these rules strictly so the codebase, Wire Protocol `v1.0` contract, documentation, and agentic AI skill remain continuously accurate and synchronized.

---

## 1. Repository Layout

- `contracts.go`, `panel.go`, `resource.go`, `page.go`, `routes.go`, `package.go`, … — Root `filago` package (`Panel`, `Resource[T]`, `RelationManager`, `Cluster`, `Plugin`, `TenantProvider`, routes, Reverb channels, `laravel.Package`).
  - Resources: `resource.go` and `policy.go` (interfaces), `bound_resource.go`, `resource_actions.go`, `resource_records.go`, `resource_pages.go`, `form.go`, `table_params.go`, `parent_scope.go`, `relation_manager.go`.
  - Requests: `routes.go`, `request.go`, `endpoints.go` (sub-protocol handlers), `tokens.go`, `evalcontext.go`, `response.go`, `shared_props.go`, `navigation.go`, `notifications.go`, `transfers.go`, `tenant_pages.go`.
  - Sign-in: `auth.go` (contracts), `laravel_auth.go`, `laravel_auth_mfa.go`, `mfa_store.go`, `auth_limits.go`, `auth_pages.go`, `sign_in.go`, `mfa_pages.go`, `profile_pages.go`.
  - Texts: `translator.go` (server) and `translator_interface.go` (texts of `@filago/react`).
- `wire/v1.go` — Canonical Wire Protocol `v1.0` Go JSON structs.
- `security/` — HMAC-SHA256 `ContextSigner` and MFA (`TOTP`, email OTP, recovery codes).
- `data/` & `data/laravelgo/` — `Repository[T]`, boot-compiled `FieldAccessor[T]`, `MemoryRepository[T]`, and `go.laravel.com/model` adapter.
- `schema/` — Immutable AST (`Node`, `ReactiveNode`, `Blueprint`), `EvalContext`, reactive patch engine, Form Fields, Layouts, Primes, Infolist Entries, validation, HTML sanitizer, and `DiskUploadStager`.
- `table/` — Columns (display & inline), Filters, nested `QueryBuilderFilter`, Summarizers, Grouping, Tabs, session persistence, and cell rollback engine.
- `action/` — Unified `Action`, `ActionGroup`, lazy `/_action/mount` + `/_action/submit` stack, bulk chunking, and streaming CSV Import/Export.
- `widget/` — Concurrent widgets (`StatsOverview`, `Chart`, `TableWidget`, `Custom`) via `go.laravel.com/task` and `inertia.Defer`.
- `notify/` — Flash, Database (`filago_notifications`), Reverb notifications, and canonical DB migrations.
- `internal/` — Small helpers that more than one package uses: `convert` (loose values to numbers, times, and display text), `dotpath` (values in nested state), `message` (`:name` placeholders), `naming` (labels from identifiers), `optional` (variadic flags), and `report` (errors to the application log).
- `commands/` — Laravel Go CLI generators (`make:filago-*`, with templates in `commands/templates/`) and `filago:prune-tmp-uploads`.
- `filagotest/` — In-memory testing DSL built on `go.laravel.com/laraveltest`.
- `packages/core/` — `@filago/core` TypeScript Wire `v1.0` types and sub-protocol clients.
- `packages/react/` — `@filago/react` Inertia v3 page shells, Tailwind CSS v4 `.fg-*` tokens, and `createFilagoReactApp` registry.
- `examples/commerce/` — End-to-end multi-tenant example panel tested with `filagotest`.
- `docs/` — Shipped Markdown reference docs bundled with the Go module.
- `.agents/skills/building-with-filago/` — Reusable agentic AI skill for building with and maintaining Filago.

---

## 2. Verification Commands

Run all applicable checks after every change before committing:

```bash
# Go formatting, vetting, and race-detected tests (Go 1.27+)
gofmt -w .
go vet ./...
go test -race -count=1 ./...

# Frontend workspace build, typecheck, and unit tests (Node 22+)
npm run build
npm run typecheck
npm test
```

Check the exact installed `go.laravel.com` Markdown docs before modifying any Laravel Go integration:

```bash
go list -m -f '{{.Dir}}/docs' go.laravel.com
```

Never guess `go.laravel.com` APIs from Laravel PHP or older Go frameworks.

---

## 3. Non-Negotiable Architecture & Security Invariants

1. **Immutable AST after `Boot()`:** Never mutate `*Panel`, `*schema.Blueprint`, `*table.Blueprint`, `*action.Action`, or `schema.Node` structs during HTTP request handling. Request-scoped values live exclusively in `*schema.EvalContext` or local variables.
2. **Go Generic Erasure Boundary:** Store heterogeneous resources and relation managers in `Panel` through `RegisteredResource` / `RegisteredRelationManager`; expose typed generics (`Resource[T]`, `RelationManager[Parent, Child]`, `schema.RecordAs[T]`, `filago.BindResource`) at authoring boundaries.
3. **Server-Side Re-Evaluation on Submit:** `/_schema/evaluate` is strictly for interactive UI deltas. Final `POST`/`PUT` and `/_action/submit` handlers MUST re-run `schema.ValidateAndCollectDehydratable` and strip hidden/disabled/non-dehydrated paths before calling `FieldAccessor[T].Dehydrate`.
4. **Scoped HMAC Tokens Everywhere:** Every `_schema/evaluate`, `_schema/options`, `_table/cell`, `_table/reorder`, `_action/mount`, and `_action/submit` call MUST verify `ContextSigner` claims against `(PanelID, UserID, SessionID, TenantID)` and return `403 Forbidden` on mismatch or expiry.
5. **Zero Client SQL Identifiers:** Sort columns, search columns, filter keys, QueryBuilder rules, and aggregates MUST resolve strictly against server-side AST registries (`table.Blueprint` / `AllowedColumns`).
6. **Upload Ownership Check:** `TempUploadStager.Commit`, `Preview`, and `DeleteTemp` MUST verify the calling `UserID` matches the signed upload token owner.
7. **Wire Protocol 1:1 Lockstep:** `wire/v1.go` and `packages/core/src/wire.ts` MUST stay byte-for-byte JSON-compatible.

---

## 4. Mandatory Documentation Synchronization Contract

**Every code change MUST update its corresponding documentation in the same commit or PR.** Before finishing any task, inspect your `git diff --name-only` and update every matching target below:

| Changed Code Path | Required Documentation & Skill Updates |
| :--- | :--- |
| `wire/v1.go` or `packages/core/src/wire.ts` | Update **both** `wire/v1.go` and `packages/core/src/wire.ts` in lockstep, update [`docs/wire-protocol.md`](docs/wire-protocol.md), and update `.agents/skills/building-with-filago/references/api-cheatsheet.md`. |
| `contracts.go`, `panel.go`, `routes.go`, `package.go`, auth, MFA, and tenant files | Update [`docs/getting-started.md`](docs/getting-started.md), [`docs/architecture.md`](docs/architecture.md), [`docs/multi-tenancy-plugins.md`](docs/multi-tenancy-plugins.md), and `README.md` (if public entry points changed). |
| `resource*.go`, `bound_resource.go`, `relation_manager.go`, `policy.go`, `page.go` | Update [`docs/resources.md`](docs/resources.md), [`docs/capabilities.md`](docs/capabilities.md), and `.agents/skills/building-with-filago/references/api-cheatsheet.md`. |
| `schema/` | Update [`docs/schemas.md`](docs/schemas.md) and [`docs/capabilities.md`](docs/capabilities.md). |
| `table/` | Update [`docs/tables.md`](docs/tables.md) and [`docs/capabilities.md`](docs/capabilities.md). |
| `action/` | Update [`docs/actions.md`](docs/actions.md) and [`docs/capabilities.md`](docs/capabilities.md). |
| `widget/` or `notify/` | Update [`docs/widgets-notifications.md`](docs/widgets-notifications.md) and [`docs/capabilities.md`](docs/capabilities.md). |
| `data/` or `data/laravelgo/` | Update [`docs/architecture.md`](docs/architecture.md) and [`docs/resources.md`](docs/resources.md). |
| `security/` | Update [`docs/architecture.md`](docs/architecture.md) and [`docs/wire-protocol.md`](docs/wire-protocol.md). |
| `commands/` or `filagotest/` | Update [`docs/cli-and-testing.md`](docs/cli-and-testing.md), `README.md` (CLI list), and `.agents/skills/building-with-filago/SKILL.md`. |
| `packages/core/` or `packages/react/` | Update `packages/core/README.md` or `packages/react/README.md`, [`docs/getting-started.md`](docs/getting-started.md), and [`docs/multi-tenancy-plugins.md`](docs/multi-tenancy-plugins.md). |
| Any user-visible feature, breaking change, or bug fix | Add an entry to [`CHANGELOG.md`](CHANGELOG.md) under `## [Unreleased]` (or the active release section). |

### Documentation Quality Rules
- Every code snippet in `README.md` and `docs/*.md` MUST use real exported Go/TypeScript symbols that compile against the current tree—never invent placeholder methods.
- Keep `docs/README.md` index links synchronized whenever adding or renaming files under `docs/`.
- Keep `.agents/skills/building-with-filago/` synchronized whenever adding new packages, CLI commands, fields, columns, or patterns.

---

## 5. Skills

Load `.agents/skills/building-with-filago/SKILL.md` whenever building an application with Filago, adding a new Filago component, or auditing documentation drift.
