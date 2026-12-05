# Architecture & Security

Filago is built around a strict three-stage pipeline designed for high-concurrency Go HTTP servers:

```text
Immutable Blueprint AST (Boot)  ──▶  Per-Request Evaluation (EvalContext)  ──▶  Wire Protocol v1.0 DTOs
```

## 1. Immutable Boot-Time Blueprints (`go test -race` Safe)

Every `Panel`, `schema.Blueprint`, `table.Blueprint`, `data.FieldAccessor[T]`, and `action.Registry` is constructed once at boot time:

- `Panel.Boot()` runs `Plugin.Register(p)`, validates slug uniqueness, ensures an HMAC `ContextSigner`, freezes the panel via `atomic.Bool`, and runs `Plugin.Boot(p)`.
- Mutating a `Panel` after `Boot()` panics with `filago.ErrPanelAlreadyBooted`.
- HTTP requests allocate a fresh `*schema.EvalContext` and never write to AST nodes.

## 2. Go Generics & Type Erasure

Because Go slices are invariant (`[]Resource[Order]` cannot be stored alongside `[]Resource[Customer]`), Filago cleanly separates authoring types from runtime storage:

- **Authoring layer (generic):** `Resource[T]`, `RelationManager[Parent, Child]`, `schema.Builder[T]`, `table.Builder[T]`, `data.Repository[T]`, `data.FieldAccessor[T]`, `schema.RecordAs[T](ec)`.
- **Runtime layer (non-generic):** `RegisteredResource`, `RegisteredRelationManager`, `schema.Node`, `*schema.Blueprint`, `*table.Blueprint`.
- Bridge them with `filago.BindResource(res)` and `filago.BindRelationManager(rm)`.

## 3. Decoupled Data Layer (`data` & `data/laravelgo`)

Resources talk to `data.Repository[T]` rather than coupling directly to ORM internals:

- **`data/laravelgo.New[T](cfg)`**: Official adapter wrapping `go.laravel.com/model.Query[T]` with automatic tenant scoping, soft-delete column handling, strict column allow-lists, and concurrent summaries via `go.laravel.com/task`.
- **`data.NewMemoryRepository[T](cfg)`**: Thread-safe in-memory repository supporting full filtering, nested AND/OR QueryBuilder clauses, search, sorting, pagination, soft deletes, summaries, and reordering—ideal for tests and custom data sources.
- **`data.CompileAccessor[T]()`**: Compiles struct reflection index paths once at boot for dot-notation `Hydrate` and allow-listed `Dehydrate`.

## 4. Security Invariants

1. **HMAC-SHA256 Scoped Tokens (`security.HMACSigner`):** Every sub-protocol call verifies `ContextClaims{PanelID, TenantID, UserID, SessionID, Resource, RecordKey, Operation, ExpiresAt}` in constant time. Cross-user, cross-session, cross-tenant, or expired replays return `403 Forbidden`. Cell/reorder endpoints require a table-scoped token with a matching record key; action tokens are bound to the submitted operation and record key.
2. **Server Re-Evaluation on Final Submit:** `_schema/evaluate` drives interactive UI only. Final `POST`/`PUT` and `_action/submit` re-run `schema.ValidateAndCollectDehydratable`, stripping tampered hidden, disabled, or `Dehydrated(false)` paths before `Dehydrate`.
3. **Zero Client SQL Identifiers:** Sort columns, search fields, filter keys, QueryBuilder rules, grouping keys, and aggregates are resolved strictly from server-side AST registries (`table.Blueprint` and `AllowedColumns`); unknown group keys are dropped and page sizes are clamped.
4. **Two-Phase Upload Ownership (`schema.DiskUploadStager`):** Files upload into `filago-tmp/` and return HMAC tokens bound to `ownerID`. `Commit`, `Preview`, and `DeleteTemp` reject mismatched users with `ErrUploadOwnerMismatch` (`403`). Resource forms and ActionSubmit commit staged tokens automatically; empty upload secrets panic at construction.
5. **RichEditor HTML Sanitization (`schema.SanitizeHTML`):** Built on `golang.org/x/net/html`, stripping `<script>`, `<iframe>`, `on*` event attributes, and non-`http(s)/mailto` URLs before persistence.
6. **Multi-Factor Authentication (`security/mfa.go`):** Ships RFC 6238 TOTP generation/verification with skew windows and `otpauth://` URIs, numeric email OTP generators, and SHA-256 hashed single-use recovery codes. These are primitives; panel login/MFA challenge enforcement must be mounted by the host application or a future plugin.
7. **Stable Signing Key:** Configure `Panel.ContextSigner(...)` or set `FILAGO_SIGNING_KEY`; otherwise `Boot()` generates a process-local random key, which invalidates tokens across restarts/replicas.
