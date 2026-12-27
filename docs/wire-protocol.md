# Wire Protocol v1.0

**Go Package:** `github.com/itbm-labs/filago/wire` (`wire/v1.go`)  
**TypeScript Package:** `@filago/core` (`packages/core/src/wire.ts`)  
**Constant:** `wire.Version = "1.0"` / `WIRE_VERSION = '1.0'`

> **Sync Rule:** `wire/v1.go` and `packages/core/src/wire.ts` are kept strictly 1:1. Any schema change must update both files and this document together.

## Endpoint Map

Panel auth routes mount under `{panel}` (on `Panel.Domain()` if set). Authenticated panel routes mount under `{base}` — `/{panel}` for single-tenant or subdomain-tenanted panels (`SubdomainTenantProvider`), or `/{panel}/{tenant}` for path-slug multi-tenancy:

| Endpoint | Method | Auth / Token | Purpose |
| :--- | :--- | :--- | :--- |
| `/{panel}/login` | `GET`, `POST` | Public | Inertia `Filago/Auth` login view & rate-limited login submission. |
| `/{panel}/logout` | `POST` | Panel Session | Logs out via `AuthProvider.Logout` and clears MFA session state. |
| `/{panel}/register` | `GET`, `POST` | Public | Optional user registration (`Panel.Registration()`). |
| `/{panel}/password-reset`, `/password-reset/{token}` | `GET`, `POST` | Public | Optional password reset link request & confirmation (`Panel.PasswordReset()`). |
| `/{panel}/email/verify`, `/email/verification-notification`, `/email/verify/{id}/{hash}` | `GET`, `POST` | Authenticated | Optional email verification gate & resend (`Panel.EmailVerification()`). |
| `/{panel}/mfa`, `/mfa/setup`, `/mfa/enable`, `/mfa/email-otp/send` | `GET`, `POST` | Authenticated | Optional MFA challenge, forced TOTP enrolment (with QR SVG via `security.GenerateQRCodeSVG`), and Email OTP delivery (`Panel.MFA()` / `EmailOTPProvider`). |
| `/{panel}/tenants/new` | `GET`, `POST` | Authenticated | Tenant registration page & submission (`TenantRegistrar`). The form has its own `_schema/*` and `_uploads/*` endpoints under this URL. |
| `{base}/profile`, `/profile/password`, `/profile/mfa*` | `GET`, `PUT`, `POST`, `DELETE` | Panel + Tenant | Profile update, password update, and MFA management: `POST /profile/mfa/setup`, `POST /profile/mfa/enable`, `POST /profile/mfa/recovery-codes`, and `DELETE /profile/mfa` (`Panel.Profile()` with `Panel.MFA()`). New recovery codes and turning off MFA need the current password. |
| `{base}/tenant-profile` | `GET`, `PUT` | Panel + Tenant | Tenant workspace settings (`TenantProfileProvider`). |
| `{base}/...` | `GET`, `POST`, `PUT`, `DELETE` | Panel + Tenant | Standard Inertia v3 pages, Resource CRUD, `FormPage` `POST` submits, and partial reloads (`router.reload({ only: ['table'] })`). |
| `{base}/_search` | `GET` | Panel + Tenant | Concurrent Global Search (`Cmd+K`) across authorized resources (`?q=...&limit=...`), returning `wire.SearchResult` hits with optional inline `actions`. |
| `{base}/_schema/evaluate` | `POST` | Panel + Tenant + `context_token` | Revision-guarded reactive form evaluation (`Live()` fields) returning delta `state_patch` & `node_patches` (rejects table-scoped tokens). |
| `{base}/_schema/options` | `POST` | Panel + Tenant + `context_token` | Option search for `Select` and similar fields (`SchemaOptionsRequest`). Form options reject table-scoped tokens. Filter options need a table-scoped token. |
| `{base}/_schema/validate-step` | `POST` | Panel + Tenant + `context_token` | Per-step server validation for `Wizard` (`WizardValidateRequest` → `200` or `422` `WizardValidateResponse`; rejects table-scoped tokens). |
| `{base}/_table/cell` | `PATCH` | Panel + Tenant + `context_token` | Inline editable cell mutation returning `200` updated cell or `403`/`422` `previous_cell` rollback metadata (re-asserts tenant and parent foreign keys). |
| `{base}/_table/reorder` | `POST` | Panel + Tenant + `context_token` | Drag-and-drop row reordering (`Reorder` policy enforced). |
| `{base}/_relation/table` | `GET` | Panel + Tenant + `context_token` | JSON `TablePayload` for a parent resource's `RelationManager` (`?resource=...&record=...&relation=...&context_token=...` + table query params; signed `context_token` bound to `(PanelID, TenantID, UserID, SessionID, Resource, RecordKey)` is required). |
| `{base}/_action/mount` | `POST` | Panel + Tenant + `context_token` | Lazy hydration of Action modals & nested modal stacks returning signed `action_token`. |
| `{base}/_action/submit` | `POST` | Panel + Tenant + `action_token` | Server-validated Action execution returning `ActionOutcome` (`close`, `halt`, `push_modal`, `redirect`, `reload`, `download`). |
| `{base}/_uploads/stage` | `POST` | Panel + Tenant | Multipart upload to `filago-tmp/` with MIME sniffing, returning `201 Created` signed upload token + `FileMeta`. |
| `{base}/_uploads/preview/{token}` | `GET` | Panel + Tenant + Owner Match | Streams staged file preview strictly to the uploading user with `Content-Security-Policy: sandbox` and `Content-Disposition: attachment` for active MIME types (`html`, `svg`, `xml`, `javascript`). |
| `{base}/_uploads/{token}` | `DELETE` | Panel + Tenant + Owner Match | Deletes a staged temporary upload (`204 No Content`). |
| `{base}/_exports/download` | `GET` | Panel + Tenant + Owner Match | Downloads a user/tenant-scoped CSV or XLSX export (`?id=...`) from storage. |
| `{base}/_imports/failed` | `GET` | Panel + Tenant + Owner Match | Downloads failed-row CSV report for a user/tenant-scoped import (`?id=...`). |
| `{base}/_notifications` | `GET`, `DELETE` | Panel + Tenant | Lists `filago_notifications` (`GET`) or clears all user notifications (`DELETE`). |
| `{base}/_notifications/read` | `POST` | Panel + Tenant | Marks a single notification (`{"id": "..."}`) or all unread notifications as read. |
| `{base}/_notifications/{id}` | `DELETE` | Panel + Tenant | Deletes a single database notification owned by the current user (`204 No Content`). |

**Responses to a refused request:** A browser (Inertia) request without a session, a verified email address, or MFA is redirected to the page that solves it. A JSON client gets `401` or `403`. A request body that is not correct gives `400`.

## Shared Inertia Props (`wire.SharedProps`)

Every authenticated panel response shares `wire.SharedProps` under Inertia prop key `"filago"`:

- `wire_version`: `"1.0"`
- `panel` (`wire.PanelConfig`): `id`, `path`, `brand_name`, `brand_logo`, `dark_mode_brand_logo`, `brand_logo_height`, `favicon`, `font`, `max_content_width`, `vite_theme`, `locale`, `dir` (`"ltr"` | `"rtl"`), `dark_mode` (`"system"` | `"light"` | `"dark"`), `colors` (`ColorPalette`), `layout` (`LayoutConfig`: `top_navigation`, `sidebar_collapsible`, `spa_prefetch`, optional `topbar` and `navigation` visibility flags), `sub_navigation_position` (`"start"` | `"end"` | `"top"`), `unsaved_changes_alerts`, `database_notifications`, `notifications_poll_interval`, `unread_notifications_count`, `global_search_url`, `global_search_key_bindings`, `upload_stage_url`, `auth_urls` (`AuthURLConfig`: `login`, `logout`, `register`, `password_reset`, `email_verify`, `email_verify_resend`, `profile`, `mfa`), `translations` (`map[string]string`), and `reverb` (`ReverbConfig`).
- `auth` (`wire.AuthProps`): `user` (`UserSummary`), active `tenant`, switchable `tenants` (each with its `url`), `tenant_registration_url`, `tenant_profile_url`, `tenant_billing_url`, `tenant_menu`, `profile_url`, and `logout_url`.
- `navigation` (`[]wire.NavGroup`): sorted groups with `group`, `icon`, `collapsible`, `collapsed`, and `items` (`NavItem` supporting `label`, `url`, `icon`, `active`, `external`, `open_in_new_tab`, and `badge`).
- `sub_navigation` (`[]wire.NavItem`): optional record-level sub-navigation links (from `RecordSubNavigationResource[T]`).
- `user_menu` (`[]wire.UserMenuItem`): topbar user menu entries.
- `breadcrumbs` (`[]wire.Breadcrumb`): active trail derived from cluster, resource, record title, and page.
- `cluster` (`*wire.ClusterNav`): optional active cluster sub-navigation bar.
- `render_hooks` (`map[string][]wire.RenderHookEntry`): slot-keyed frontend injection entries.
- `flash_notifications` (`[]wire.Notification`): one-time toast notifications queued via `notify.Broadcaster.SendFlash`.

## Global Search Payloads

- **`wire.SearchResult`**: `resource` (slug), `resource_label` (name of the resource for the user), `title`, `url`, `details` (`map[string]string`), and optional `actions` (`[]ActionDescriptor`, populated via `GlobalSearchActionsResource[T]`).

## Schema & Reactive Evaluation Payloads

- **Context token claims:** a `context_token` is opaque to the client. For a nested resource, it also contains the key of the parent record (`pk`). All sub-protocol endpoints use the signed parent key to authorise the parent and to limit the query to its children.
- **`wire.SchemaPayload`**: `context_token`, `revision`, `state`, and `nodes` (`[]SchemaNode`). `state` contains the values of form fields only. An infolist entry has its display text in `props.formatted`. It has `props.value` only when it is an icon, image, key-value, or custom entry.
- **`wire.SchemaEvalRequest`**: `wire_version`, `context_token`, `revision`, `trigger_path`, `trigger_event` (`"change"` | `"blur"`), `dirty_paths`, optional `prev_state`, and `state`. `prev_state` is the state of the last evaluation that the client applied, not the state before the last keystroke. The server uses it for `oldVal` in `AfterStateUpdated` and sends only the nodes that differ between the two states.
- **`wire.SchemaEvalResponse`**: `wire_version`, `revision`, `state_patch`, `node_patches`, `errors`, and `a11y_announcements`.
- **`wire.NodePatch`**: `visible`, `disabled`, `required`, `label`, `helper_text`, `options`, `options_append`, `clear_options`, `props_patch`, and `children` (for dynamic container/repeater updates). A `null` value in `props_patch` removes that prop from the node.
- **`wire.WizardValidateRequest` / `wire.WizardValidateResponse`**: sends `context_token`, `wizard_id`, `step_index`, and `state`; returns `{ wire_version, valid, errors? }`.
- **`wire.SchemaOptionsRequest`**: `wire_version`, `context_token`, `path`, `search`, and `state` (the values of the form, for options that depend on other fields).
- **`wire.SchemaOptionsResponse`**: `{ wire_version, options }`.

## Table & Inline Cell Payloads

- **`wire.TablePayload`**: `table_id`, `context_token`, `persist_session`, `defer_loading`, `defer_filters`, `striped`, `poll_interval`, `select_all_across_pages`, `deselect_after_bulk`, `hidden_columns`, `empty_state` (`TableEmptyState`: `heading`, `description`, `icon`, `actions`), `card_grid`, `reorderable`, `reorderable_columns`, `tabs`, `query` (`TableQueryState`), `active_indicators`, `columns`, `filters_schema`, `header_actions`, `bulk_actions`, `rows`, `groups`, `summaries`, and `pagination` (`PaginationState`).
- **`wire.TableColumn`**: `key`, `kind` (`"text"` | `"icon"` | `"image"` | `"color"` | `"split"` | `"stack"` | `"panel"` | `"custom"` | `"select_inline"` | `"toggle_inline"` | `"text_input_inline"` | `"checkbox_inline"`), `label`, `sortable`, `toggleable`, `visible`, `copyable`, `align` (`"start"` | `"center"` | `"end"`), `wrap`, `props`, and `children` (nested columns inside `split`/`stack`/`panel`).
- **`wire.TableRow`**: `key`, `group`, `url` (row navigation URL), `record_action` (row click action name), `classes` (per-row CSS classes from `RecordClasses`), `trashed`, `cells`, and `actions`.
- **`wire.CellValue`**: `value` (only for inline editable, icon, and custom columns), `formatted` (display text, always present), `badge_color`, `icon`, `url`, `open_in_new_tab`, `tooltip`, `description`, `description_above`, `description_below`, and `extra`.
- **Inline mutations & reorder**: `TableCellMutationRequest`, `TableCellMutationResponse` (`cell`, `notifications`), `TableCellMutationError` (`error`, `previous_cell`; the client restores its own copy when `previous_cell` is absent), and `TableReorderRequest`.

## Lazy Action & Stacked Modal Payloads

- **`wire.ActionDescriptor`**: `name`, `label`, `icon`, `color`, `url`, `opens_modal` (always present; `false` means that the client submits the action at once), `disabled`, `badge`, `badge_color`, `key_bindings`, `a11y_label`, and `group` (for `ActionGroup` dropdowns).
- **`wire.ActionMountRequest`**: `wire_version`, `context_token`, `mount_stack` (`[]MountFrame`), `bulk_record_keys`, `select_all`, and `table_query`.
- **`wire.ActionMountResponse`**: `wire_version`, `operation`, `action_token`, `modal` (`ModalConfig`), and optional `schema`.
- **`wire.ModalConfig`**: `heading`, `description`, `icon`, `icon_color`, `width`, `slide_over`, `sticky_header`, `sticky_footer`, `submit_label` (empty when there is nothing to submit), `submit_color`, `cancel_label`, `close_by_click`, `close_by_escape`, `a11y_role`, and `extra_footer_actions`.
- **`wire.ActionSubmitRequest`**: `wire_version`, `action_token`, `mount_stack`, `bulk_record_keys`, `select_all`, `table_query`, and `state`.
- **`wire.ActionSubmitResponse`**: `wire_version`, `outcome` (`ActionOutcome`: `type`, `redirect_url`, `download_url`, `reload_props`, `push_frame`, `parent_state_patch`, `parent_node_patches`, `notifications`), and `errors`.

## Widgets & Notifications

- **`wire.WidgetPayload`**: a deferred widget has `defer` and `loading`, and its data is in the page prop `widget_<id>`. `failed` is `true` when the data could not be loaded.
- **`wire.NotificationAction`**: `external` makes the browser open the URL itself, for example to download a file.

## Reverb Real-Time Envelopes

| Channel | Event | Payload Struct | Key Fields |
| :--- | :--- | :--- | :--- |
| `filago.{panel}.tenant.{tenant}.broadcast` (or `filago.{panel}.broadcast`) | `filago.resource.changed` | `wire.ResourceChangedEvent` | `resource`, `reload_targets` |
| `filago.{panel}.tenant.{tenant}.user.{user}` (or `filago.{panel}.user.{user}`) | `filago.job.progress` | `wire.JobProgressEvent` | `job_id`, `kind`, `label`, `status`, `processed_rows`, `successful_rows`, `total_rows`, `failed_rows`, `download_url`, `failed_rows_url` |
| `filago.{panel}.tenant.{tenant}.user.{user}` (or `filago.{panel}.user.{user}`) | `filago.notification.received` | `wire.NotificationReceivedEvent` | `notification` |
