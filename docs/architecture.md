# Architecture & Security

Filago is built around a strict three-stage pipeline designed for high-concurrency Go HTTP servers:

```text
Immutable Blueprint AST (Boot)  ──▶  Per-Request Evaluation (EvalContext)  ──▶  Wire Protocol v1.0 DTOs
```

## 1. Immutable Boot-Time Blueprints (`go test -race` Safe)

Every `Panel`, `schema.Blueprint`, `table.Blueprint`, `data.FieldAccessor[T]`, and `action.Registry` is constructed once at boot time:

- `Panel.Boot()` runs `Plugin.Register(p)`, reports conflicts between URLs, unknown clusters, and unknown parent resources, ensures an HMAC `ContextSigner`, freezes the panel via `atomic.Bool`, and runs `Plugin.Boot(p)`.
- `schema.NewBlueprint(...)` deduplicates any colliding layout/node IDs deterministically (`_2`, `_3`, …) before freezing.
- Mutating a `Panel` after `Boot()` panics with `filago.ErrPanelAlreadyBooted`.
- HTTP requests allocate a fresh `*schema.EvalContext` (with `Parent` links for nested repeater/builder/infolist items) and never write to AST nodes.

## 2. Go Generics & Type Erasure

Because Go slices are invariant (`[]Resource[Order]` cannot be stored alongside `[]Resource[Customer]`), Filago cleanly separates authoring types from runtime storage:

- **Authoring layer (generic):** `Resource[T]`, `RelationManager[Parent, Child]`, `LaravelAuthProvider[U]`, `schema.Builder[T]`, `table.Builder[T]`, `data.Repository[T]`, `data.FieldAccessor[T]`, `schema.RecordAs[T](ec)`.
- **Runtime layer (non-generic):** `RegisteredResource`, `RegisteredRelationManager`, `RecordSource` (the table and actions that a resource and a relation manager share), `schema.Node`, `*schema.Blueprint`, `*table.Blueprint`.
- Bridge them with `filago.BindResource(res)` and `filago.BindRelationManager(rm)`.

## 3. Decoupled Data Layer (`data` & `data/laravelgo`)

Resources talk to `data.Repository[T]` (plus optional `data.TrashedFinder[T]`, `data.PivotRepository[Parent, Child]`, and `data.AssociateRepository[Parent, Child]`) rather than coupling directly to ORM internals:

- **`data/laravelgo.New[T](cfg)`**: Official adapter wrapping `go.laravel.com/model.Query[T]` with automatic tenant scoping (including verifying tenant ownership on `Update`), fail-closed `AllowedColumns` (rejecting arbitrary client columns when empty), escaped `LIKE` wildcard matching (`%`, `_`, with `!` as the escape character on every database), strict filter operator and `between` validation, soft-delete column handling (`FindTrashed`/`IsTrashed`), 20 filter operators (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `not_contains`, `starts_with`, `ends_with`, `in`, `not_in`, `null`, `not_null`, `between`, `date_eq`, `date_gt`, `date_lt`, `is_true`, `is_false`) + nested AND/OR QueryBuilder groups, eager loading (`EagerLoads`), relationship counts/aggregates (`WithCounts`, `WithAggregates` via `data.RelationAggregate`), offset & cursor pagination, and concurrent summaries via `go.laravel.com/task`.
- **`data/laravelgo.NewRelated[Parent, Child](cfg)`**: Immutable relationship-scoped repository (`has_many`, `has_many_through`, `belongs_to_many`, `morph_many`, `morph_to_many`) backed by `go.laravel.com/model.Related[Child]`, implementing `Repository[Child]`, `TrashedFinder[Child]`, `PivotRepository[Parent, Child]` (`Attach`, `Detach`, `Sync` with tenant & target existence checks), and `AssociateRepository[Parent, Child]` (`Associate`, `Dissociate`). Call `.ForParent(parent)` per request without mutating the shared instance.
- **`data/laravelgo.UniqueCheck[T]` & `data/laravelgo.ExistsCheck[T]`**: Ready-to-use `schema.UniqueCheckFunc` and `schema.ExistsCheckFunc` callbacks backed by `go.laravel.com/model`.
- **`data.NewMemoryRepository[T](cfg)`**: Thread-safe in-memory repository implementing `Repository[T]` and `TrashedFinder[T]` with the full filter operator matrix, nested AND/OR groups, search, sorting, pagination, soft deletes, summaries, and reordering.
- **Helpers:** `data.CompileAccessor[T]()` (boot-compiled dot-notation `Hydrate` / allow-listed `Dehydrate`), `data.FindIncludingTrashed`, `data.IsRecordTrashed`, `data.CollectMatchingKeys`, and `data.EachMatchingRecord` (exports and select-all bulk actions).

The adapters agree on these rules:

- An empty text value becomes `NULL` in a nullable (pointer) field. A value that does not fit the field gives a `data.FieldValueError`, which the user sees as a validation error.
- A record without a value in a column matches only the `null` operator. Operators such as `neq` and `not_in` do not match it.
- An unknown operator or an incomplete `between` range returns `data.ErrInvalidColumn` instead of an unfiltered result.
- Average, minimum, and maximum of no records have no value.
- An invalid cursor shows the first page.
- Row reordering keeps the positions of the rows that are not on the page. `data.MoveRows` calculates the new positions.

## 4. Authentication, MFA, Profile & i18n (`auth.go`, `laravel_auth.go`, `sign_in.go`, `security/`, `translator.go`)

- **`filago.AuthProvider`** (with embeddable `filago.BaseAuthProvider`, optional `filago.PasswordVerifier`, and optional `filago.EmailOTPProvider`) powers integrated panel login, logout, registration, password reset, email verification, profile/password updates, TOTP MFA challenge/enrolment, and Email OTP verification.
- **`filago.LaravelAuthProvider[U]`** (attached via `filago.WithLaravelAuth[U](panel, cfg...)` or `panel.WithAuthProvider(...)`) integrates `go.laravel.com/auth`, `go.laravel.com/hash`, `go.laravel.com/model`, `go.laravel.com/rate` (with a built-in fail-closed in-memory token bucket fallback when `rate` is absent, dual-key IP + email throttling, registration rate limiting, and generic error responses to prevent account enumeration), and `security/mfa.go`.
- **Middleware enforcement:** When `Panel.EmailVerification()` or `Panel.MFA()` is enabled alongside an `AuthProvider`, panel middleware fails closed (`503 Service Unavailable`) on `MFAStatus` store errors and enforces verified email and completed MFA session state (including interactive forced MFA enrolment via `/mfa/setup` and `/mfa/enable`, which return `403` to a user who already has MFA until the session passes the challenge) before allowing access to protected routes. Disabling MFA on `/profile/mfa` requires verifying the user's current password.
- **`filago.MFAStore`** persists per-user TOTP secrets and SHA-256 recovery code hashes. `filago.NewMemoryMFAStore()` is for tests and prototypes only, because it loses all data when the process stops. A code works only once: the used time step is in the application cache, so this is also correct with more than one server.
- **MFA enrolment** uses only the secret that the server keeps in the session. The server ignores a secret from the client. Recovery codes are shown once, have 80 bits, and need the current password to be generated again. Spaces, dashes, and letter case in a recovery code do not matter.
- **Order of the checks:** verified email first, then MFA. Browser requests go to the correct page and return to the requested page after sign-in. JSON clients get `401` or `403`.
- **Password reset and email verification links** use the routes of the panel. You do not need to define your own routes.
- **Low-level MFA & QR primitives (`security/mfa.go`, `security/qrcode.go`):** `GenerateTOTPSecret`, `TOTPProvisioningURI`, `GenerateTOTP`, `VerifyTOTP`, `VerifyTOTPStep`, unbiased `GenerateNumericOTP`, `GenerateRecoveryCodes`, `HashRecoveryCode`, `VerifyRecoveryCode`, `GenerateQRCodeMatrix`, and pure-Go ISO/IEC 18004 `GenerateQRCodeSVG` (exposed on `TOTPSetup.QRSVG`).
- **Internationalisation (`translator.go`):** Implement `filago.Translator` or build a catalog with `filago.NewMapTranslator().Add(locale, messages)` and wire via `panel.Translator(...)` or `panel.Translations(locale, messages)` to localise both server validation errors (`EvalContext.T`) and `@filago/react` shell/table/modal copy (`PanelConfig.Translations`).
  - The texts of your application (labels, headings, option labels, notification titles) use the English text as the key, for example `"Order #": "Bestellnr."`.
  - Built-in messages have a key: `validation.*`, `auth.*`, `messages.*`, and `ui.*` (texts of `@filago/react`). `translator.go` and `translator_interface.go` list all keys with their English text.

## 5. Security Invariants

1. **HMAC-SHA256 Scoped Tokens (`security.HMACSigner`):** Every sub-protocol call verifies `ContextClaims{PanelID, TenantID, UserID, SessionID, Resource, ParentKey, Page, RecordKey, Operation, ExpiresAt}` in constant time (requiring exact session-ID match — no untrusted `X-Filago-Session` header fallback). Cross-user, cross-session, cross-tenant, or expired replays return `403 Forbidden`. Table-scoped tokens are rejected on `/_schema/*`; `/_table/cell` and `/_table/reorder` require table-scoped tokens; `/_relation/table` requires a signed parent-bound `context_token`; action tokens bind to the submitted operation and record key. For a nested resource, `ParentKey` keeps every sub-protocol call inside the authorised parent record.
2. **Strict Authorization & Fail-Closed Defaults:** Enable `panel.StrictAuthorization(true)` to fail closed via `filago.DenyAllPolicy[T]` whenever a resource omits a custom `Policy()`. Relation Managers default nil write callbacks to the parent resource's `Update` policy (`filago.ParentCanUpdate`), bulk actions validate all submitted `bulk_record_keys` against the tenant, the parent record, and the policy, `DashboardPage.WithCanAccess` gates both `GET` and `POST` on the panel root, and `RequiresPasswordConfirmation()` fails closed when no `PasswordVerifier` is configured.
3. **Server Re-Evaluation & Invariant Field Re-Assertion on Submit:** `_schema/evaluate` drives interactive UI only. Final `POST`/`PUT` and `_action/submit` re-run `schema.ValidateAndCollectDehydratable`, strip tampered hidden, disabled, or `Dehydrated(false)` / `Saved(false)` paths, validate choice fields (`Select`, `Radio`, `CheckboxList`, `ToggleButtons`, `TableSelect`, `ModalTableSelect`) against server-registered options, ignore values for hidden, disabled, and read-only fields (also inside a disabled repeater or builder), discard unknown action state keys when `Action.Schema == nil`, and re-assert `tenant_id` and parent `ForeignKey` on updates and inline cell mutations.
4. **Zero Client SQL Identifiers:** Sort columns, search fields, filter keys, QueryBuilder rules, grouping keys, and aggregates are resolved strictly from server-side AST registries (`table.Blueprint` and `AllowedColumns`); empty `AllowedColumns` fails closed, LIKE wildcards are escaped, unknown group keys are dropped, and page sizes are clamped.
5. **Two-Phase Upload Ownership, Existing-State Verification, Rollback & Sandboxed Previews (`schema.DiskUploadStager`):** `Stage` sniffs raw file bytes via `http.DetectContentType`, stores files in `filago-tmp/`, and returns HMAC tokens bound to `ownerID`. `Inspect`, `Commit`, `Preview`, and `DeleteTemp` reject mismatched users or expired tokens with `403 Forbidden`. Preview responses set `Content-Security-Policy: sandbox` and force `Content-Disposition: attachment` for HTML/SVG/XML/JS payloads. `schema.CommitUploads` accepts a path that is not an upload token only when the saved record already has it in the same field. It returns a `*schema.CommittedUploads`: call `Finish()` after the record is saved, or `Rollback()` to delete the new files when the save fails.
6. **RichEditor & HTML Column/Entry Sanitization (`schema.SanitizeHTML` + `@filago/react` `sanitizeHtml`):** Server-side sanitization uses `golang.org/x/net/html` (applied to `RichEditor`, `Select.AllowHTML`, and HTML columns/entries), backed by defence-in-depth client-side `sanitizeHtml` and `safeExtraAttributes` allow-listing in `@filago/react`. `sanitizeHtml` uses the same allow-list as `schema.SanitizeHTML` and gives the same result in the browser and in server-side rendering.
7. **Stable Signing Key:** Configure `Panel.ContextSigner(...)` or set `FILAGO_SIGNING_KEY`; otherwise `Boot()` generates a process-local random key, which invalidates tokens across restarts/replicas.
8. **Transfer Ownership Scoping:** Export downloads (`/_exports/download`) and failed import reports (`/_imports/failed`) strictly scope lookups (`action.FindExport` / `action.FindImport`) to the authenticated `UserID` and active `TenantID`.
9. **Only Form Values Reach the Client:** `SchemaPayload.state` contains the values of form fields only. For an infolist entry, a table cell, or an image, the client gets the display text. The typed `value` is present only where the component needs it (see [Wire Protocol](wire-protocol.md)). A hidden *layout* sends no entry values, but the value of a hidden *form field* still reaches the client, because the form needs it. Do not put secrets in form fields.
10. **Error Messages:** The user sees the text of an error from application code only when `web.Errorf` made it with a 4xx status. All other errors give a general message with status 500 and go to the error log.
