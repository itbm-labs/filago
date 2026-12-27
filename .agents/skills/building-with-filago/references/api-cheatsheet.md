# Filago Exact API Cheatsheet

## Panel, Auth, i18n & Package (`github.com/itbm-labs/filago`)

```go
p := filago.NewPanel("admin").
    SetPath("/admin").
    BrandName("Acme Ops").
    DarkModeBrandLogo("/logo-dark.svg").
    BrandLogoHeight("2rem").
    Font("Inter").
    MaxContentWidth("84rem").
    Locale("en-GB", "ltr").
    Translations("en-GB", map[string]string{"table.search": "Search records…"}). // or .Translator(filago.NewMapTranslator().Add(...))
    DarkMode("system").
    Topbar(true).
    Navigation(true).
    GlobalSearchKeyBindings("mod+k", "/").
    StrictAuthorization(true). // defaults resources without Policy() to DenyAllPolicy[T]{}
    DatabaseTransactions().
    UnsavedChangesAlerts().
    DatabaseNotifications(true, "30s").
    SubNavigationPosition("start").
    NavigationGroups(filago.NavGroupConfig{Label: "Shop", Icon: "heroicon-o-shopping-bag", Collapsible: true, Sort: 1}).
    NavigationItems(wire.NavItem{Label: "Docs", URL: "https://example.com/docs", External: true, OpenInNewTab: true}).
    TenantMenuItems(wire.UserMenuItem{Label: "Billing", URL: "/billing", Icon: "heroicon-o-credit-card"}).
    ContextSigner(security.MustHMACSigner(key)).
    WithUploadStager(stager).
    Tenant(tenantProvider). // optional: SubdomainTenantProvider, TenantRegistrar, TenantProfileProvider, TenantBillingProvider
    Clusters(filago.Cluster{Slug: "settings", Title: "Settings"}).
    Pages(
        filago.NewDashboard("Overview", statsWidget, chartWidget).WithFiltersSchema(filterBP).WithActions(exportAction).WithCanAccess(authFn),
        filago.NewPage("billing", "Billing").ClusterSlug("settings").WithSchema(formBP).InitialState(loadFn).OnSubmit(saveFn).WithActions(syncAction).HeaderWidgets(w1).FooterWidgets(w2),
    ).
    Resources(filago.BindResource(&OrderResource{Repo: orderRepo})).
    Plugins(&MyPlugin{}).
    RenderHook("panels::topbar.end", hookFn). // slots: topbar.{start,end}, sidebar.nav.{start,end}, page.{start,end}, content.{start,end}, footer
    Login().Registration().PasswordReset().EmailVerification().Profile().MFA()

filago.WithLaravelAuth[User](p, filago.LaravelAuthConfig[User]{
    TOTPIssuer: "Acme Ops",
    MFAStore:   filago.NewMemoryMFAStore(), // for development; use a DB-backed filago.MFAStore in production
    // Optional: SendEmailOTP + EmailOTPTTL for EmailOTPProvider
}) // or p.WithAuthProvider(customProvider) / p.UserResolver(fn)

// First-class Laravel Go installation (mounts routes, channels, migrations, action.Jobs(), schedule):
laravel.Options{
    Middleware: func(m *laravel.Middleware, _ *config.Config) {
        m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{}) // required for sign-in
    },
    Packages: []laravel.Package{
        filago.Package(p).WithCommands(commands.All(stager)...),
    },
}
```

### Resource, Policy & Relation Extensions
- Resource extension interfaces: `NamedResource`, `LabelledResource`, `ClusteredResource`, `NestedResource` + `ParentScopedResource`, `SingularResource`, `ModalResource`, `GlobalSearchableResource[T]`, `GloballySearchableAttributesResource`, `GlobalSearchURLResource[T]`, `GlobalSearchActionsResource[T]`, `ActionableResource`, `RecordTitleResource[T]`, `RecordSubNavigationResource[T]`, `FormSubActionsResource`, `ReplicableResource` + `ReplicateMutator[T]`.
- Policies & security helpers: `ResourcePolicy[T]`, `AllowAllPolicy[T]`, `DenyAllPolicy[T]`, `AbilityPolicy[U, T]`, `ParentCanUpdate(ctx)`, `CurrentPanelURL(ctx)`, `security.VerifyTOTPStep`, `security.GenerateQRCodeSVG`, `security.GenerateQRCodeMatrix`.
- Interactive `RelationManager[Parent, Child]`: `RelationKey`, `Label`, `Kind`, `ForeignKey`, `Repo`, `ForParent`, `BuildTable`, `Form`, `Infolist`, `PivotSchema`, `Actions`, `CanView`/`CanCreate`/`CanEdit`/`CanDelete`/`CanAttach`/`CanDetach`/`CanAssociate`/`CanDissociate` (nil write callbacks default to parent `Update`), `AttachFn`/`DetachFn`/`AssociateFn`/`DissociateFn`, `SearchAttachableOptions`. Wrap via `filago.BindRelationManager(rm)`.

## Data Repositories (`data` & `data/laravelgo`)

```go
repo := laravelgo.New(laravelgo.Config[Order]{
    KeyOf:            func(o Order) string { return strconv.FormatInt(o.ID, 10) },
    TenantColumn:     "tenant_id",
    SoftDeleteColumn: "deleted_at",
    AllowedColumns:   map[string]struct{}{"id": {}, "number": {}, "status": {}, "total_cents": {}},
    SearchColumns:    []string{"number", "status"},
    TabScopes: map[string]func(*model.Builder[Order]) *model.Builder[Order]{
        "unpaid": func(q *model.Builder[Order]) *model.Builder[Order] { return q.WhereEq("status", "pending") },
    },
})

relRepo := laravelgo.NewRelated[Order, LineItem](laravelgo.RelatedConfig[Order, LineItem]{
    Relation: "line_items",
}) // Call relRepo.ForParent(order) per request; implements Repository, TrashedFinder, PivotRepository, AssociateRepository
```

- Helpers: `data.EachMatchingRecord`, `data.MoveRows`, `data.Replicate`, `data.TrashedFinder[T]`, `data.PivotRepository[Parent, Child]`, `data.AssociateRepository[Parent, Child]`, `data.RelationAggregate`, `data.FindIncludingTrashed`, `data.IsRecordTrashed`, `data.CollectMatchingKeys`, `laravelgo.UniqueCheck[T]`, `laravelgo.ExistsCheck[T]`.
- Filter operators (20 + nested AND/OR groups, escaped LIKE wildcards, fail-closed `AllowedColumns`): `eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `not_contains`, `starts_with`, `ends_with`, `in`, `not_in`, `null`, `not_null`, `between`, `date_eq`, `date_gt`, `date_lt`, `is_true`, `is_false`.

## Unified Schemas (`schema`)

- **Layouts & Primes:** `Grid`, `Section` (`Aside`, `Compact`, `Contained`, `Collapsible`, `HeaderActions`, `FooterActions`, `Relationship`), `Tabs` (`ActiveTab`, `PersistTabInQueryString`) + `Tab` (`Badge`, `BadgeFn`), `Wizard` (`StartOnStep`, `Skippable`, `PersistStepInQueryString`, `SubmitAction`, `ValidateWizardStepByID`) + `WizardStep`, `Fieldset`, `Split`, `Flex`, `Group`, `FusedGroup`, `Callout`, `EmptyState`, `TextPrime`, `ImagePrime`, `IconPrime`, `UnorderedListPrime`, `EmbeddedActions`. Duplicate IDs auto-deduplicate (`_2`, `_3`, …).
- **Fields (25):** `TextInput` (`.MoneyMask`), `Textarea` (`.Autosize`), `HiddenField`, `Slider`, `ColorPicker`, `CodeEditor`, `Select` (`.Relationship` auto-loading, `AllowHTML` sanitized, server option allow-list validation, `CreateOptionAction`, `EditOptionAction`, `GetSearchResultsUsing`), `TableSelect`, `ModalTableSelect`, `Checkbox`, `CheckboxList`, `Toggle`, `ToggleButtons`, `Radio`, `DateTimePicker`, `DatePicker`, `TimePicker`, `RichEditor`, `MarkdownEditor`, `FileUpload` (`AcceptedFileTypes`, `MaxSizeKB`, `ImageEditor`, `Disk`, `Directory`), `Repeater`, `BuilderField` + `BuilderBlock`, `TagsInput`, `KeyValue`, `CustomField`, `ViewField`.
- **Field Lifecycle:** `FormatStateUsing`, `DehydrateStateUsing`, `Dehydrated`, `DehydratedFn`, `Saved`, `Live`, `LiveOnBlur`, `LiveDebounce`, `AfterStateUpdated`.
- **Uploads:** `NewDiskUploadStager(disk, secret, opts...)` (MIME byte sniffing + sandboxed previews), `UploadInspector`, `UploadFilenameCommitter`, `CommittedUploadCleaner`, `CommitUploads(ec, bp, state)` → `*CommittedUploads` (`Finish()`, `Rollback()`).
- **Entries (Infolists):** `TextEntry` (`Badge`, `Copyable`, `Money`, `Numeric`, `DateTime`, `Since`, `Limit`, `Words`, `Weight`, `HTML`, `Markdown`, `Bulleted`, `ListWithLineBreaks`), `IconEntry`, `ImageEntry`, `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry` (per-item evaluation), `CustomEntry`, `ViewEntry`.
- **Rules (35, localized via `ec.T`):** `Required`, `MinLength`, `MaxLength`, `Email`, `URL`, `Regex`, `Numeric`, `Integer`, `Boolean`, `Min`, `Max`, `Between`, `Alpha`, `AlphaNum`, `UUID`, `IP`, `JSON`, `StartsWith`, `EndsWith`, `In`, `NotIn`, `Distinct`, `Confirmed`, `Same`, `Different`, `RequiredIf`, `RequiredUnless`, `RequiredWith`, `RequiredWithout`, `After`, `AfterOrEqual`, `Before`, `BeforeOrEqual`, `Unique(ignoreRecord, scopedToTenant, fn)`, `Exists(scopedToTenant, fn)`. Your own rule: `.Rules(func(ec *schema.EvalContext, label string, value any) string { … })`.
- **Context:** `ec.Get(path)`, `ec.Set(path, val)` (supports `../` parent paths via `ec.Parent`), `ec.Text(text, params)`, `ec.T(key, fallback, params)`, `ec.WithState(state)`, `ec.LoadRelationshipOptions`, `schema.RecordAs[T](ec)`.

## Tables (`table`)

- **Columns:** `TextColumn`, `IconColumn`, `ImageColumn` (`.Disk` URL resolution), `ColorColumn`, `CustomColumn`, layout columns (`SplitColumns`, `StackColumns`, `PanelColumn`), inline editable (`SelectColumn`, `ToggleColumn`, `TextInputColumn`, `CheckboxColumn`). Relation aggregates: `.Counts`, `.Exists`, `.SumRelation`, `.AvgRelation`, `.MinRelation`, `.MaxRelation`.
- **Filters:** `NewFilter`, `SelectFilter`, `TernaryFilter` (`.Nullable()`), `TrashedFilter`, `FormFilter`, `DateRangeFilter`, `QueryBuilderFilter` + typed constraints (`TextConstraint`, `NumberConstraint`, `BooleanConstraint`, `DateConstraint`, `SelectConstraint`).
- **Builder & Execution:** `EmptyState`, `EmptyStateActions`, `RecordURL`, `RecordAction`, `RecordClasses`, `Poll`, `Striped`, `DeferFilters`, `DeferLoading`, `SelectAllAcrossPages`, `DeselectAfterBulk`, `EagerLoad`, `CardGrid`, `Reorderable`, `ReorderableColumns`, `Groups`, `Tabs`, `PersistSession` (`HiddenColumns`, `ResetSession`, selective `MergeSessionPreferences`), `ExecuteWithRecords`, `bp.BuildQuerySpec`.
- **Summaries:** `Sum`, `Average`, `Count`, `Range`.

## Actions (`action`)

- **Core:** `action.New(name)`, `action.ActionGroup(...)`, `AsRow()` / `AsHeader()` / `AsBulk()`, `WithDisabled`, `WithBadge`, `WithBadgeColor`, `WithModalIcon`, `WithModalSubmitColor`, `WithCloseByEscape`, `WithStickyModalHeader`, `WithStickyModalFooter`, `WithExtraModalFooterActions`, `WithModalHeadingFn`, `AsReadOnly`, `RequiresPasswordConfirmation` (fail-closed), `ChunkSelectedRecords`, `BulkRestoreAction`, `BulkForceDeleteAction`, `DetachBulkAction`, `DissociateBulkAction`, `Submit` / `SubmitWithOptions(act, ec, req, SubmitOptions{ResolveBulkKeys, ValidateBulkKeys})`.
- **Outcomes:** `action.Close()`, `action.Halt()`, `action.PushModal(frame)`, `action.Redirect(url)`, `action.Reload(props...)`, `action.Download(url)`.
- **Import / Export & Queue Jobs:** `ExportCSV`, `ExportXLSX`, `WriteXLSX`, `Export` (`ExportFormatCSV`/`ExportFormatXLSX`), `ImportCSV`, `ImportCSVWithMapping`, `ExtractColumnMap`, `SampleCSV`, `WriteFailedRowsCSV`, `ExportAction`, `ExportActionWithColumns`, `ExportActionWithFormat`, `ImportAction`, `ImportActionWithMapping`, `ReverbProgressReporter`, `Jobs()`, `ExportJob`, `ImportJob`, `RegisterExportJobHandler`, `RegisterImportJobHandler`, `DispatchExportJob`, `DispatchImportJob`, `CreateExportRecord`/`UpdateExportRecord`/`FindExport`/`ListExports`, `CreateImportRecord`/`UpdateImportRecord`/`FindImport`/`ListImports`.

## Widgets & Notifications (`widget`, `notify`)

- `widget.NewStatsOverview`, `widget.NewChart`, `widget.NewTableWidget[T]` (`.WithPollInterval`), `widget.NewCustom` (`.WithPollInterval`), `widget.EvaluateAll`, `widget.BuildInertiaProps(ctx, widgets, filters, panelChannel)`. All widget types embed `widget.Base[W]` (`With*` methods).
- `notify.Success/Info/Warning/Danger`, `notify.NewLaravelBroadcaster()`, `notify.FlashNotifications`, `notify.ListDatabase`, `notify.CountUnread`, `notify.MarkRead`, `notify.MarkAllRead`, `notify.DeleteDatabase`, `notify.ClearDatabase`, `notify.BroadcastResourceChanged`, `notify.Migrations()`.

## Wire v1.0 Sub-Protocol Endpoints (`wire`, `routes.go`)

- `/mfa`, `/mfa/setup`, `/mfa/enable`, `/mfa/email-otp/send`, `/_search`, `/_schema/evaluate`, `POST /_schema/options` (`SchemaOptionsRequest`), `/_schema/validate-step`, `/_table/cell`, `/_table/reorder`, `/_relation/table` (signed `context_token` required), `/_action/mount`, `/_action/submit`, `/_uploads/stage`, `/_uploads/preview/{token}`, `DELETE /_uploads/{token}`, `/_exports/download`, `/_imports/failed`, `GET/DELETE /_notifications`, `POST /_notifications/read`, `DELETE /_notifications/{id}`.

## Testing (`filagotest`)

- `ft := filagotest.New(t, panel, filagotest.WithSQLite(), filagotest.WithMigrations()).ActingAs(user).Tenant("acme")`
- High-level DSL (`filagotest/dsl.go`): `FillForm`, `FillEditForm`, `SearchTable`, `FilterTable`, `SortTable`, `CallAction`, `CallTableAction`, `CallBulkAction`.
- Low-level methods: `Login`, `Logout`, `Visit`, `VisitProfile`, `VisitResource`, `VisitCreate`, `VisitView`, `VisitEdit`, `StoreResource`, `UpdateResource`, `DeleteResource`, `GlobalSearch`, `EvaluateSchema`, `SearchOptions`, `ValidateWizardStep`, `FetchRelationTable`, `MutateCell`, `MountAction`, `SubmitAction`, `StageUpload`, `DeleteUpload`.
- Assertions: `AssertTableTotal`, `AssertValidationError`, `AssertActionOutcome`, `AssertNotificationTitle`, `AssertFormSet`, `AssertFormHasErrors`, `AssertFormHasNoErrors`, `AssertCanSeeTableRecords`, `AssertCanNotSeeTableRecords`, `AssertTableColumnExists`, `AssertTableColumnVisible`, `AssertTableColumnHidden`, `TableToken`, `SchemaToken`.

## Frontend (`@filago/core` & `@filago/react`)

- `@filago/core`: `createFilagoEndpoints`, `csrfHeaders`, `FilagoRouter`, `createDefaultRouter`, `SchemaEvaluatorClient`, `validateWizardStep`, `ActionStackClient` (`patchLayer`), `mutateTableCell`, `reorderTableRows`, `stageUpload`, `deleteStagedUpload`, `subscribeFilagoReverb`, `subscribeChannelEvents`, `safeParseJson`, `extractErrorMessage`, `FilagoRequestError`.
- `@filago/react`: `createFilagoReactApp({ fields, entries, columns, widgets, pages, icons, hooks, router })`, `FilagoProvider`, `useFilagoRegistry`, `useFilagoRouter`, `useRegisterUnsavedChanges`, `FilagoIcon`, `RenderHookSlot`, `TableRenderer`, `SchemaRenderer`, `QueryBuilderInput`, `buildThemeVariables`, `usePanelTheme`, `TranslationsProvider`, `useTranslate`, `useLocale`, `useFocusTrap`, `useEscapeKey`, `useOutsideClick`, `useDetailsOutsideClose`, `sanitizeHtml`, `safeExtraAttributes`, stylesheets (`@filago/react/styles.css` & `@filago/react/theme.css`), plus all 8 built-in pages (`Filago/Dashboard`, `Filago/ResourceIndex`, `Filago/ResourceForm`, `Filago/ResourceView`, `Filago/Auth`, `Filago/Profile`, `Filago/TenantForm`, `Filago/CustomPage`).
