# Architecture & Security

Filago is built around a strict three-stage pipeline designed for high-concurrency Go HTTP servers:

```text
Immutable Blueprint AST (Boot)  ──▶  Per-Request Evaluation (EvalContext)  ──▶  Wire Protocol v1.0 DTOs
```

## 1. Immutable Boot-Time Blueprints (`go test -race` Safe)

Every `Panel`, `schema.Blueprint`, `table.Blueprint`, `data.FieldAccessor[T]`, and `action.Registry` is constructed once at boot time:

- `Panel.Boot()` runs `Plugin.Register(p)`, validates slug uniqueness, ensures an HMAC `ContextSigner`, freezes the panel via `atomic.Bool`, and runs `Plugin.Boot(p)`.
- `schema.NewBlueprint(...)` deduplicates any colliding layout/node IDs deterministically (`_2`, `_3`, …) before freezing.
- Mutating a `Panel` after `Boot()` panics with `filago.ErrPanelAlreadyBooted`.
- HTTP requests allocate a fresh `*schema.EvalContext` (with `Parent` links for nested repeater/builder/infolist items) and never write to AST nodes.

## 2. Go Generics & Type Erasure

Because Go slices are invariant (`[]Resource[Order]` cannot be stored alongside `[]Resource[Customer]`), Filago cleanly separates authoring types from runtime storage:

- **Authoring layer (generic):** `Resource[T]`, `RelationManager[Parent, Child]`, `LaravelAuthProvider[U]`, `schema.Builder[T]`, `table.Builder[T]`, `data.Repository[T]`, `data.FieldAccessor[T]`, `schema.RecordAs[T](ec)`.
- **Runtime layer (non-generic):** `RegisteredResource`, `RegisteredRelationManager`, `InteractiveRelationManager`, `schema.Node`, `*schema.Blueprint`, `*table.Blueprint`.
- Bridge them with `filago.BindResource(res)` and `filago.BindRelationManager(rm)`.

## 3. Decoupled Data Layer (`data` & `data/laravelgo`)

Resources talk to `data.Repository[T]` (plus optional `data.TrashedFinder[T]`, `data.PivotRepository[Parent, Child]`, and `data.AssociateRepository[Parent, Child]`) rather than coupling directly to ORM internals:

- **`data/laravelgo.New[T](cfg)`**: Official adapter wrapping `go.laravel.com/model.Query[T]` with automatic tenant scoping, soft-delete column handling (`FindTrashed`/`IsTrashed`), strict column allow-lists, 20 filter operators (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `not_contains`, `starts_with`, `ends_with`, `in`, `not_in`, `null`, `not_null`, `between`, `date_eq`, `date_gt`, `date_lt`, `is_true`, `is_false`) + nested AND/OR QueryBuilder groups, eager loading (`EagerLoads`), relationship counts/aggregates (`WithCounts`, `WithAggregates` via `data.RelationAggregate`), offset & cursor pagination, and concurrent summaries via `go.laravel.com/task`.
- **`data/laravelgo.NewRelated[Parent, Child](cfg)`**: Immutable relationship-scoped repository (`has_many`, `has_many_through`, `belongs_to_many`, `morph_many`, `morph_to_many`) backed by `go.laravel.com/model.Related[Child]`, implementing `Repository[Child]`, `TrashedFinder[Child]`, `PivotRepository[Parent, Child]` (`Attach`, `Detach`, `Sync`), and `AssociateRepository[Parent, Child]` (`Associate`, `Dissociate`). Call `.ForParent(parent)` per request without mutating the shared instance.
- **`data/laravelgo.UniqueCheck[T]` & `data/laravelgo.ExistsCheck[T]`**: Ready-to-use `schema.UniqueCheckFunc` and `schema.ExistsCheckFunc` callbacks backed by `go.laravel.com/model`.
- **`data.NewMemoryRepository[T](cfg)`**: Thread-safe in-memory repository implementing `Repository[T]` and `TrashedFinder[T]` with the full filter operator matrix, nested AND/OR groups, search, sorting, pagination, soft deletes, summaries, and reordering.
- **Helpers:** `data.CompileAccessor[T]()` (boot-compiled dot-notation `Hydrate` / allow-listed `Dehydrate`), `data.FindIncludingTrashed`, `data.IsRecordTrashed`, and `data.CollectMatchingKeys` (for select-all bulk actions).

## 4. Authentication, MFA & Profile (`auth.go`, `security/`)

- **`filago.AuthProvider`** (with embeddable `filago.BaseAuthProvider` and optional `filago.PasswordVerifier`) powers integrated panel login, logout, registration, password reset, email verification, profile/password updates, and TOTP MFA challenge enforcement.
- **`filago.LaravelAuthProvider[U]`** (attached via `filago.WithLaravelAuth[U](panel, cfg...)` or `panel.WithAuthProvider(...)`) integrates `go.laravel.com/auth`, `go.laravel.com/hash`, `go.laravel.com/model`, `go.laravel.com/rate` (per-minute rate limiting on login, password reset, email verification resend, and MFA challenges), and `security/mfa.go`.
- **Middleware enforcement:** When `Panel.EmailVerification()` or `Panel.MFA()` is enabled alongside an `AuthProvider`, panel middleware enforces verified email and completed MFA session state before allowing access to protected routes.
- **`filago.MFAStore`** persists per-user TOTP secrets and SHA-256 recovery code hashes (`filago.NewMemoryMFAStore()` is provided for tests/prototyping).
- **Low-level MFA primitives (`security/mfa.go`):** `GenerateTOTPSecret`, `TOTPProvisioningURI`, `GenerateTOTP`, `VerifyTOTP`, `GenerateNumericOTP`, `GenerateRecoveryCodes`, `HashRecoveryCode`, and `VerifyRecoveryCode`.

## 5. Security Invariants

1. **HMAC-SHA256 Scoped Tokens (`security.HMACSigner`):** Every sub-protocol call verifies `ContextClaims{PanelID, TenantID, UserID, SessionID, Resource, Page, RecordKey, Operation, ExpiresAt}` in constant time. Cross-user, cross-session, cross-tenant, or expired replays return `403 Forbidden`. Cell/reorder endpoints require a table-scoped token; action tokens are bound to the submitted operation and record key.
2. **Server Re-Evaluation on Final Submit:** `_schema/evaluate` drives interactive UI only. Final `POST`/`PUT` and `_action/submit` re-run `schema.ValidateAndCollectDehydratable`, stripping tampered hidden, disabled, or `Dehydrated(false)` / `Saved(false)` paths before `Dehydrate`.
3. **Zero Client SQL Identifiers:** Sort columns, search fields, filter keys, QueryBuilder rules, grouping keys, and aggregates are resolved strictly from server-side AST registries (`table.Blueprint` and `AllowedColumns`); unknown group keys are dropped and page sizes are clamped.
4. **Two-Phase Upload Ownership & MIME Sniffing (`schema.DiskUploadStager`):** `Stage` sniffs raw file bytes via `http.DetectContentType` to reject spoofed MIME types, stores files in `filago-tmp/`, and returns HMAC tokens bound to `ownerID`. `Inspect`, `Commit`, `Preview`, and `DeleteTemp` reject mismatched users or expired tokens with `403 Forbidden`. `schema.CommitUploads` validates per-field `AcceptedFileTypes` and `MaxSizeKB` via `UploadInspector` and promotes tokens only after form/action validation succeeds.
5. **RichEditor & HTML Column/Entry Sanitization (`schema.SanitizeHTML`):** Built on `golang.org/x/net/html`, stripping `<script>`, `<iframe>`, `on*` event attributes, and non-`http(s)/mailto` URLs before persistence or HTML display.
6. **Stable Signing Key:** Configure `Panel.ContextSigner(...)` or set `FILAGO_SIGNING_KEY`; otherwise `Boot()` generates a process-local random key, which invalidates tokens across restarts/replicas.
7. **Transfer Ownership Scoping:** Export downloads (`/_exports/download`) and failed import reports (`/_imports/failed`) strictly scope lookups (`action.FindExport` / `action.FindImport`) to the authenticated `UserID` and active `TenantID`.
