# Wire Protocol v1.0

**Go Package:** `github.com/itbm-labs/filago/wire` (`wire/v1.go`)  
**TypeScript Package:** `@filago/core` (`packages/core/src/wire.ts`)  
**Constant:** `wire.Version = "1.0"` / `WIRE_VERSION = '1.0'`

> **Sync Rule:** `wire/v1.go` and `packages/core/src/wire.ts` are kept strictly 1:1. Any schema change must update both files and this document together.

## Endpoint Map

All panel routes mount under `{panel}` (or `{panel}/{tenant}` when `TenantProvider` is configured):

| Endpoint | Method | Auth / Token | Purpose |
| :--- | :--- | :--- | :--- |
| `/{panel}/login`, `/register`, `/password-reset`, `/mfa` | `GET` | Public | Optional Inertia `Filago/Auth` views. |
| `/{panel}/...` | `GET` | Panel + Tenant | Standard Inertia v3 page visits & partial reloads (`router.reload({ only: ['table'] })`). |
| `/{panel}/_search` | `GET` | Panel + Tenant | Concurrent Global Search (`Cmd+K`) across authorized resources (`?q=...&limit=...`). |
| `/{panel}/_schema/evaluate` | `POST` | Panel + Tenant + `context_token` | Revision-guarded reactive form evaluation (`Live()` fields) returning delta `state_patch` & `node_patches`. |
| `/{panel}/_schema/options` | `GET` | Panel + Tenant + `context_token` | Async searchable `Select` options (`?context_token=...&path=...&search=...`). |
| `/{panel}/_table/cell` | `PATCH` | Panel + Tenant + `context_token` | Inline editable cell mutation returning `200` updated cell, or `403`/`404`/`422` with `previous_cell` rollback metadata (omitted on `404` and on `403` unknown-column guards, where no authoritative old cell exists). |
| `/{panel}/_table/reorder` | `POST` | Panel + Tenant + `context_token` | Drag-and-drop row reordering (`Reorder` policy enforced). |
| `/{panel}/_action/mount` | `POST` | Panel + Tenant + `context_token` | Lazy hydration of Action modals & nested modal stacks returning signed `action_token`. |
| `/{panel}/_action/submit` | `POST` | Panel + Tenant + `action_token` | Server-validated Action execution returning `ActionOutcome` (`close`, `halt`, `push_modal`, `redirect`, `reload`, `download`). |
| `/{panel}/_uploads/stage` | `POST` | Panel + Tenant | Multipart upload to `filago-tmp/` returning `201 Created` signed upload token + `FileMeta`. |
| `/{panel}/_uploads/preview/{token}` | `GET` | Panel + Tenant + Owner Match | Streams staged file preview strictly to the uploading user. |
| `/{panel}/_notifications` | `GET` | Panel + Tenant | Lists persisted `filago_notifications` for the notification bell drawer. |
| `/{panel}/_notifications/read` | `POST` | Panel + Tenant | Marks a single notification (`{"id": "..."}`) or all unread notifications as read. |

## Shared Inertia Props (`filago`)

Every authenticated panel response shares `wire.SharedProps` under Inertia prop key `"filago"`:
- `wire_version`: `"1.0"`
- `panel`: branding, theme palette, locale, `dir` (`"ltr"` | `"rtl"`), dark mode, layout toggles, URLs, and Reverb channel names.
- `auth`: current `user`, active `tenant`, and switchable `tenants`.
- `navigation`: sorted `[]NavGroup` filtered by resource/page authorization.
- `cluster`: optional active `ClusterNav` sub-navigation bar.
- `render_hooks`: slot-keyed frontend injection entries (`panels::topbar.end`, etc.).

## Reverb Real-Time Envelopes

| Channel | Event | Payload Struct |
| :--- | :--- | :--- |
| `filago.{panel}.tenant.{tenant}.broadcast` (or `filago.{panel}.broadcast`) | `filago.resource.changed` | `wire.ResourceChangedEvent` |
| `filago.{panel}.tenant.{tenant}.user.{user}` (or `filago.{panel}.user.{user}`) | `filago.job.progress` | `wire.JobProgressEvent` |
| `filago.{panel}.tenant.{tenant}.user.{user}` (or `filago.{panel}.user.{user}`) | `filago.notification.received` | `wire.NotificationReceivedEvent` |

## Sub-Protocol Error Envelope

Where no typed error struct applies, sub-protocol endpoints return the minimal envelope
`{"wire_version": "1.0", "error": "<message>"}` with a suitable HTTP status:

| Endpoint | Status | Condition |
| :--- | :--- | :--- |
| `/_table/reorder` | `403` | `Reorder` policy denied or resource/tenant mismatch. |
| `/_action/submit` | `4xx` | Action authorization or execution failure without a typed `Outcome`. |
| `/_uploads/stage` | `422` | Upload too large or MIME type not allowed. |

Typed error envelopes: `wire.TableCellMutationError` (`/_table/cell`) and the `halt` + validation-errors form of `wire.ActionOutcome` (`/_action/submit`).

## Security Model

- **HMAC scoped tokens:** `_schema/evaluate`, `_schema/options`, `_table/cell`, `_table/reorder`,
  `_action/mount`, and `_action/submit` all verify `security.ContextSigner` claims against
  `(PanelID, UserID, SessionID, TenantID)` plus operation scope, returning `403 Forbidden` on
  mismatch or expiry.
- **Upload staging:** `/_uploads/stage` is authenticated by the panel guard (session user +
  tenant access) and returns an *owner-bound* HMAC `up_*` token. Commit on form save, preview,
  and deletion re-verify that the caller's `UserID` matches the token owner; a mismatch is
  `403 Forbidden`. Abandoned staged files are removed by the scheduled `filago:prune-tmp-uploads`
  command.
- **Server-side re-evaluation:** `_schema/evaluate` only drives UI interactivity. Final
  `POST`/`PUT` and `/_action/submit` handlers re-run visibility/disabled/dehydrated rules and
  validation before dehydrating state, stripping tampered hidden/disabled fields.
- **Zero client SQL identifiers:** sort columns, search columns, filter keys, QueryBuilder
  rules, aggregates, and reorder columns are resolved exclusively against server-side AST
  registries and re-checked against `Repository` `AllowedColumns` before any query is built.
