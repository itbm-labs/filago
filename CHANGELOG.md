# Changelog

All notable changes to Filago will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Integrated Panel Authentication, Profile & MFA (`auth.go`):**
  - Added `filago.AuthProvider`, `filago.BaseAuthProvider`, `filago.PasswordVerifier`, `filago.MFAStore`, `filago.MemoryMFAStore`, and `filago.LaravelAuthProvider[U]` (`filago.WithLaravelAuth[U]` / `Panel.WithAuthProvider`) integrating `go.laravel.com/auth`, `go.laravel.com/hash`, `go.laravel.com/model`, `go.laravel.com/rate` (per-minute rate limiting), and `security/mfa.go`.
  - Mounted full auth, registration, password reset, email verification, MFA challenge, and profile/password/TOTP management routes with middleware enforcement for email verification and MFA sessions.
- **Full Multi-Tenancy Lifecycle & Navigation Configuration (`contracts.go`, `panel.go`, `router.go`):**
  - Added `SubdomainTenantProvider` (subdomain pattern tenancy), `TenantRegistrar` (`GET/POST {path}/tenants/new`), `TenantProfileProvider` (`GET/PUT {base}/tenant-profile`), and `TenantBillingProvider` (`BillingURL` + middleware `EnsureSubscribed`).
  - Added `NavGroupConfig`, `Panel.NavigationGroups`, `Panel.NavigationItems`, `Panel.TenantMenuItems`, `Panel.SubNavigationPosition`, and `Panel.DatabaseNotifications(enabled, pollInterval...)`.
- **Resources, Interactive Relation Managers & Custom Pages (`resource.go`, `page.go`, `data/laravelgo/relations.go`):**
  - Added `RecordTitleResource[T]`, `RecordSubNavigationResource[T]`, `FormSubActionsResource`, `ReplicableResource`, and `ReplicateMutator[T]`.
  - Upgraded `RelationManager[Parent, Child]` into `InteractiveRelationManager` with `Form`, `Infolist`, `PivotSchema`, custom `Actions`, `Attach`/`Detach`/`Associate`/`Dissociate` actions, inline cell editing, reordering, bulk key resolution, and `GET /{panel}/_relation/table`.
  - Added `data/laravelgo.NewRelated[Parent, Child]` implementing `Repository[Child]`, `TrashedFinder[Child]`, `PivotRepository[Parent, Child]`, and `AssociateRepository[Parent, Child]`, plus `laravelgo.UniqueCheck[T]` and `laravelgo.ExistsCheck[T]`.
  - Added `data.TrashedFinder[T]`, `data.FindIncludingTrashed`, `data.IsRecordTrashed`, `data.CollectMatchingKeys`, `data.RelationAggregate`, and 20 filter operators + nested AND/OR groups across both `data/laravelgo` and `data.MemoryRepository`.
  - Upgraded `CustomPageBuilder` with `WithSchema`, `InitialState`, `OnSubmit`, `WithActions`, `HeaderWidgets`, and `FooterWidgets`, and added `DashboardPage.WithActions`.
- **Unified Schema Engine Upgrades (`schema/`):**
  - Added deterministic duplicate layout/node ID deduplication (`_2`, `_3`, …), `EvalContext.Parent` with `../` relative path traversal, `Field.FormatStateUsing`, `Field.DehydrateStateUsing`, `Field.Saved`, `Section.Relationship` path prefixing, selective `BuilderField` block templates/validation, per-item `RepeatableEntry` evaluation, and rich fluent Field/Entry/Layout helpers.
  - Added `POST /{panel}/_schema/validate-step` + `schema.ValidateWizardStepByID` for server-side per-step `Wizard` validation.
  - Added 23 new built-in validation rules (`Integer`, `Boolean`, `Between`, `Alpha`, `AlphaNum`, `UUID`, `IP`, `JSON`, `StartsWith`, `EndsWith`, `NotIn`, `Distinct`, `Confirmed`, `Same`, `Different`, `RequiredIf`, `RequiredUnless`, `RequiredWith`, `RequiredWithout`, `After`, `AfterOrEqual`, `Before`, `BeforeOrEqual`).
  - Added raw-byte MIME sniffing (`http.DetectContentType`), `UploadInspector` with per-field `AcceptedFileTypes` and `MaxSizeKB` enforcement, recursive `schema.CommitUploads`, and `DELETE /{panel}/_uploads/{token}`.
- **Table Engine Upgrades (`table/`):**
  - Added `table.ExecuteWithRecords` (eliminating N+1 policy lookups), `Blueprint.BuildQuerySpec`, layout columns (`SplitColumns`, `StackColumns`, `PanelColumn`), relationship aggregate columns (`Counts`, `Exists`, `SumRelation`, `AvgRelation`, `MinRelation`, `MaxRelation`), `FormFilter`, `DateRangeFilter`, and 5 typed QueryBuilder constraints (`TextConstraint`, `NumberConstraint`, `BooleanConstraint`, `DateConstraint`, `SelectConstraint`).
  - Added `EmptyState`, `RecordURL`, `RecordAction`, `Poll`, `Striped`, `DeferFilters`, `SelectAllAcrossPages`, `DeselectAfterBulk`, `EagerLoad`, and selective session persistence preserving unchanged keys, `HiddenColumns`, and `ResetSession`.
- **Actions, Queue Jobs, Widgets & Notifications (`action/`, `widget/`, `notify/`):**
  - Added `action.SubmitOptions` / `SubmitWithOptions` (deferred upload commits after validation + `ResolveBulkKeys` for select-all bulk actions), password confirmation (`RequiresPasswordConfirmation`), and modal/button modifiers (`WithDisabled`, `WithBadge`, `WithBadgeColor`, `WithModalIcon`, `WithStickyModalHeader`, `WithStickyModalFooter`, `WithExtraModalFooterActions`).
  - Added queue-backed `action.ExportJob` & `action.ImportJob` (auto-registered via `action.Jobs()` in `filago.Package`), `filago_exports`/`filago_imports` DB tracking helpers, `ImportCSVWithMapping`, `ExtractColumnMap`, `SampleCSV`, `WriteFailedRowsCSV`, `ExportActionWithColumns`, `ImportActionWithMapping`, and scoped download endpoints (`/_exports/download`, `/_imports/failed`).
  - Added `widget.BuildInertiaPropsWithLive` (`inertia.Defer(...).Rescue()` + `inertia.LiveOn`), `TableWidget.WithPollInterval`, `CustomWidget.WithPollInterval`, `notify.CountUnread`, `notify.DeleteDatabase`, `notify.ClearDatabase`, `DELETE /{panel}/_notifications/{id}`, and multi-flash accumulation per request.
- **Wire Protocol v1.0 (`wire/v1.go` & `packages/core/src/wire.ts`):**
  - Synchronized new Wire `v1.0` fields in lockstep (`AuthURLConfig`, `SubNavigation`, `SubNavigationPosition`, `DatabaseNotifications`, `NotificationsPollInterval`, `UnreadNotificationsCount`, `AuthProps` tenant/profile/logout URLs, `NavGroup.Icon`/`Collapsed`, `NavItem.External`/`OpenInNewTab`, `SchemaEvalRequest.PrevState`, `WizardValidateRequest`/`Response`, `NodePatch.ClearOptions`/`Children`, `TableEmptyState`, `TablePayload`/`TableColumn`/`TableRow`/`CellValue` extensions, `ActionDescriptor`/`ModalConfig`/`ActionMountRequest`/`ActionSubmitRequest` extensions, and `JobProgressEvent.SuccessfulRows`/`FailedRowsURL`).
- **Testing (`filagotest/`):**
  - Added `WithSQLite`, `Login`, `Logout`, `VisitProfile`, `ValidateWizardStep`, `FetchRelationTable`, and `DeleteUpload`.
- **Frontend Runtime (`@filago/core` & `@filago/react`):**
  - Added `FilagoRouter` / `createDefaultRouter`, `validateWizardStep`, `deleteStagedUpload`, `subscribeChannelEvents`, `ActionStackClient.patchLayer`, and safe non-JSON HTTP error parsing (`safeParseJson`, `extractErrorMessage`, `formatHttpError`) in `@filago/core`.
  - Added `FilagoIcon`, `useFilagoRouter`, `QueryBuilderInput`, `ProfilePage` (`Filago/Profile`), `TenantFormPage` (`Filago/TenantForm`), dynamic `panel.colors` theming (`buildThemeVariables`), system/light/dark mode toggle, mobile drawer, global toast stack, unread notification bell, full 22 form-field renderers (including WYSIWYG `RichEditor`, `BuilderField`, `KeyValue`, `TagsInput`, searchable/multi `Select`, and `FileUpload` with `ImageEditor`), all Infolist entries, `Split`/`Stack`/`Panel` table columns, `CardGrid`, DnD row reordering, `ActionGroup` dropdowns, bulk select-all, reactive `ActionModalStack`, and all 5 SVG chart types (`line`, `bar`, `area`, `pie`, `doughnut`) + KPI sparklines in `@filago/react`.

- **Panel Customisation, i18n, Native XLSX Export & FilamentPHP v5 Parity:**
  - Added `filago.Translator`, `filago.MapTranslator` (`NewMapTranslator`), `Panel.Translator`, `Panel.Translations`, and `EvalContext.T` for end-to-end server validation + `@filago/react` UI internationalisation.
  - Added Panel chrome/branding controls: `DarkModeBrandLogo`, `BrandLogoHeight`, `Font`, `MaxContentWidth`, `Topbar(bool)`, `Navigation(bool)`, `GlobalSearchKeyBindings`, and `StrictAuthorization(bool)` (`DenyAllPolicy[T]`).
  - Added pure-Go ISO/IEC 18004 QR code SVG generation (`security.GenerateQRCodeSVG`, `security.GenerateQRCodeMatrix`, `TOTPSetup.QRSVG`), interactive forced MFA enrolment (`/mfa/setup`, `/mfa/enable`), and `filago.EmailOTPProvider` (`SendEmailOTP`, `VerifyEmailOTP`, `/mfa/email-otp/send`).
  - Added pure-Go OOXML `.xlsx` export (`action.ExportXLSX`, `action.WriteXLSX`, `action.Export`, `action.ExportFormatCSV`, `action.ExportFormatXLSX`, `action.ExportActionWithFormat`), plus `BulkRestoreAction`, `BulkForceDeleteAction`, `DetachBulkAction`, `DissociateBulkAction`, `WithModalSubmitColor`, and `WithCloseByEscape`.
  - Added `schema.FusedGroup`, `schema.TableSelect`, `schema.ModalTableSelect`, `schema.CustomField`, `schema.ViewField`, `schema.ViewEntry`, `Field.MoneyMask`, `Field.Autosize`, and automatic `Select.Relationship` option loading (`EvalContext.LoadRelationshipOptions`).
  - Added `table.Builder.EmptyStateActions`, `RecordClasses`, `ReorderableColumns`, and `ImageColumn.Disk` storage URL resolution.
  - Added `GloballySearchableAttributesResource`, `GlobalSearchURLResource[T]`, `GlobalSearchActionsResource[T]`, and `DashboardPage.WithCanAccess`.
  - Added 5 new CLI generators (`make:filago-user`, `make:filago-theme`, `make:filago-form`, `make:filago-table`, `make:filago-infolist`), Filament-style `filagotest` DSL helpers & assertions (`FillForm`, `FillEditForm`, `SearchTable`, `FilterTable`, `SortTable`, `CallAction`, `CallTableAction`, `CallBulkAction`, `AssertFormSet`, `AssertFormHasErrors`, `AssertFormHasNoErrors`, `AssertCanSeeTableRecords`, `AssertCanNotSeeTableRecords`, `AssertTableColumnExists`, `AssertTableColumnVisible`, `AssertTableColumnHidden`), and a multi-tenant commerce example (`examples/commerce.NewMultiTenantAdminPanel`) with isolation tests.
  - Added Tailwind CSS v4 `@theme` design token export (`@filago/react/theme.css`), full 50–950 semantic CSS scales, 3 new shell Render Hook slots (`panels::page.start`, `panels::page.end`, `panels::footer`), custom accessible `DateCalendarField` popover, `TableSelectField`, syntax-highlighted `CodeEditorField`, numbered offset pagination, 3-state table sorting (`aria-sort`), column reordering, SVG chart hover tooltips, and WCAG accessibility/sanitisation utilities (`useFocusTrap`, `useOutsideClick`, `useDetailsOutsideClose`, `sanitizeHtml`, `safeExtraAttributes`).

### Changed
- `Action` now has a `Target` (`AsRow`/`AsHeader`/`AsBulk`) so registered actions are automatically surfaced in the correct table location.
- `data.QuerySpec` now carries `Pagination`, `EagerLoads`, `WithCounts`, and `WithAggregates`; the Laravel Go adapter implements real cursor pagination and relationship count/aggregate loading.
- `Panel` now emits breadcrumbs derived from the active cluster, resource, record title, and page.
- `GET /{panel}/_relation/table` now requires a valid parent-bound HMAC `context_token`, and table-scoped tokens are rejected on `/_schema/*`.
- Disabling MFA on `/profile/mfa` now requires confirming the user's current password.
- `CellMutationOutcome.previousCell` in `@filago/core` is now optional, because the server does not always send `previous_cell`.
- `SchemaEvaluatorClient` in `@filago/core` keeps the last evaluated state (`initialState`, `resetState`) and sends it as `prev_state`. A superseded or cancelled `evaluate` call now resolves with `null` instead of never settling.
- `make:filago-widget` reports an error for an unknown `--type` instead of generating a stats widget.

### Fixed
- **Security:**
  - `/mfa/setup` and `/mfa/enable` no longer let a user who has only the password replace an existing TOTP secret. They return `403` until the session passes the MFA challenge.
  - Context tokens for nested resources now contain the signed parent key (`pk`). Reactive forms, inline cells, reordering, and actions (including "select all" bulk actions) stay limited to the authorised parent record. Before this fix, they could reach the records of other parents.
  - A record key that cannot be loaded now returns `404` instead of running the action without a record.
  - `data/laravelgo` `Update` limits the write to the tenant of the record.
  - `sanitizeHtml` in `@filago/react` now parses the HTML against an allow-list. Malformed tags, such as `<img/onerror=…>`, can no longer bypass it.
- **Data:**
  - Repeater items keep their order when a record is loaded for editing.
  - CSV and XLSX exports of cursor-paginated tables no longer repeat the first page.
  - `ImportCSV` stops when the source cannot be read, instead of looping forever, and ignores a UTF-8 byte order mark.
  - Searches that contain `%`, `_`, or `\` no longer cause a syntax error on MySQL.
  - `DateRangeFilter` includes the whole last day.
  - Summaries of no rows are empty instead of `<nil>`.
  - `CompileAccessor` no longer recurses forever for a struct that refers to its own type.
  - `MemoryRepository` no longer overwrites seeded records that have numeric keys.
- **Reactive forms:** Removed props (such as a cleared badge) disappear from the page. Changes from cancelled or debounced evaluations are no longer lost. A wizard with a hidden step validates the correct step.
- **Navigation:** An item is active only when the whole path segment matches, so `/shop` is no longer active on `/shopping`.
- **Generators:** `make:filago-relation` uses `--parent` and `--child`, and generated labels are readable.
- **Tables in `@filago/react`:**
  - An inline text cell saves once on Enter, and Escape discards the change.
  - Clearing the sort order, the grouping, or one part of a filter also clears it in the saved session.
  - Relation tables keep hidden columns and show load errors.
- **Actions in `@filago/react`:**
  - An action that has neither a URL nor a modal now runs. Before, it did nothing.
  - A modal closes when its download starts, and mount errors are shown.
  - Key bindings that are one character do not run while the user types, and header action bindings work on every page.
- **Forms in `@filago/react`:**
  - "Create another" resets the whole form.
  - Repeater and builder items keep their values when they move.
  - A failed file no longer discards the other uploads of the same batch.
  - The profile page shows password errors next to the fields.
- **Dark mode in `@filago/react`:** Active items and badges use the panel colours instead of fixed amber, red, green, and blue tints.
- **Reverb in `@filago/core`:** Unsubscribing no longer removes the listeners of other components on the same channel.
- **Resource forms now submit working JSON** with PUT/POST method support, CSRF headers, 422 field-error mapping, create/edit redirects, and server-side upload commit-on-save.
- **Reactive `Live()` fields are wired into the form runtime** via `SchemaEvaluatorClient` (with `PrevState` forwarding); `state_patch`, `node_patches`, and ARIA announcements are applied in place.
- **Resource tables now expose and mount real actions** (view/edit/delete/restore/force-delete/replicate plus registry actions), inline cell mutations with rollback, search/sort/tab/page/filter navigation, column visibility, grouping headers, per-page and cursor controls.
- **FileUpload is functional end-to-end:** the React picker stages files through `/_uploads/stage`, deletes via `DELETE /_uploads/{token}`, and resource Store/Update/CustomPage/ActionSubmit commit staged tokens to their configured disk/directory only after validation succeeds.
- **Repeaters and Builders use real nested state:** `items.{uuid}.field` evaluation, validation, sanitization, upload committing, and map-to-slice dehydration are implemented, with add/remove/reorder UI.
- **Nested resources are parent-scoped:** child index/CRUD queries are filtered by `ParentForeignKey`, parent authorization runs before child handlers, and generated create/view/redirect/search URLs include the active parent.
- **Cluster navigation no longer 404s:** cluster URLs redirect to the first authorized cluster item.
- **Flash notifications reach the shared `filago` prop** (accumulating multiple notifications per request), and the notification drawer fetches `/_notifications`, marks notifications read, deletes individual notifications, and clears all.
- **Deferred dashboard widgets are collected from `widget_*` props** with `.Rescue()` fault isolation, and chart widgets render all 5 SVG chart types + sparklines.
- **Action security hardened:** hidden/disabled actions cannot mount/submit, action tokens cannot be replayed across records, cell/reorder tokens must be table-scoped, and `group_by`/per-page values are AST-validated/clamped.
- **Upload stagers reject empty HMAC secrets**, sniff raw bytes for MIME enforcement, and panel signers can be supplied via `FILAGO_SIGNING_KEY` for stable multi-instance tokens.
- **Clean-install frontend verification fixed:** `npm run typecheck` and `npm test` build `@filago/core` first.
- **`make:filago-widget --type=chart|custom` now honors its flag.**
- **Comprehensive security hardening audit fixes:**
  - Enforced strict session-ID claim verification in `security.HMACSigner` and removed the untrusted `X-Filago-Session` header fallback.
  - Added `filago.BulkKeyValidator` to validate submitted `bulk_record_keys` against authorization and tenant boundaries, re-asserted `tenant_id` and parent `ForeignKey` on updates/cell mutations, and defaulted nil `RelationManager` write callbacks to the parent resource's `Update` policy (`filago.ParentCanUpdate`).
  - Made `data/laravelgo` fail closed on empty `AllowedColumns`, verify tenant ownership on `Update`/`Attach`/`Sync`, escape SQL `LIKE` wildcards (`%`, `_`, `\`), and strictly validate filter operators and `between` bounds.
  - Hardened `auth.go` and `security/mfa.go` with TOTP time-step replay prevention (`VerifyTOTPStep`), atomic single-use recovery codes, unbiased `GenerateNumericOTP`, fail-closed MFA `503` on store error, in-memory fallback rate limiting + dual-key IP/email throttling + registration rate limit, generic login/reset errors, and fail-closed `RequiresPasswordConfirmation`.
  - Hardened uploads and HTML handling with `schema.CommitUploadsWithExisting`, committed-upload rollback cleanup (`CleanupCommittedUploads`), `Content-Security-Policy: sandbox` + `Content-Disposition: attachment` on active upload previews, `Select.AllowHTML` server sanitization, server-side choice option allow-list validation, discarding untrusted action state keys when `Action.Schema == nil`, and defence-in-depth client `sanitizeHtml` / `safeExtraAttributes`.
- **Frontend UX, state & WCAG accessibility fixes:**
  - Fixed `ActionModalStack` Escape handling, `FileUploadField` `maxFiles` overflow & `blob:` URL revocation & client MIME/size validation & `ImageEditorModal` error handling, `PanelLayout` toast timer resets & SPA `UnsavedChangesAlerts` & `html.dark` class sync, `RichEditorField` inline link input (removing `window.prompt`), `MarkdownEditorField`/`CodeEditorField` caret restoration and Escape-to-untrap keyboard mode, valid ARIA combobox/tablist/focus-trap patterns across modals/drawers/popovers, and outside-click closing on dropdowns/popovers.
- **End-to-end Laravel Go & browser runtime hardening:**
  - Switched `packages/react/styles/filago.css` design tokens from `@theme` to standard `:root` custom properties so direct JS imports (`import '@filago/react/styles.css'`) bundle cleanly with Vite/LightningCSS.
  - Updated `resolveColumnSpanStyle` and added `resolveResponsiveCount` in `@filago/react` so zero-valued breakpoints emitted by Go `encoding/json/v2` (`{default: 12, lg: 0}`) never shadow positive defaults across `WidgetGrid`, `SchemaRenderer`, and `TableRenderer` (`CardGrid`).
  - Updated `auth.go` to flash validation errors/email in session and redirect back (PRG) for HTML/Inertia form submissions while preserving `422` JSON responses for API clients.
  - Updated `resource.go` to inspect optional navigation methods (`NavLabel`, `NavIcon`, `NavGroup`, `NavSort`, `NavBadge`) independently, include a built-in `Dashboard` sidebar item (`router.go`), deduplicate `ActionGroup` child names recursively, suppress non-trashed row actions on soft-deleted rows, singularize Create/Edit page titles, and pass explicit `cancel_url`.
  - Fixed session-persisted table search clearing (`?search=`), `ActionGroup` outside-click/`Escape` closing, `ResourceViewPage` duplicate `Delete` button guard, `schema.Entry.Money` thousands separators, `RichEditorField` post-mount HTML hydration, `TagsInputField` comma splitting & `Enter` propagation, `WidgetGrid` distinct chart slice colors, and desktop table density.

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
