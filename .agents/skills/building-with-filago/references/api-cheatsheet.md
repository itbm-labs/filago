# Filago Exact API Cheatsheet

## Panel, Auth & Package (`github.com/itbm-labs/filago`)

```go
p := filago.NewPanel("admin").
    SetPath("/admin").
    BrandName("Acme Ops").
    Locale("en-GB", "ltr").
    DarkMode("system").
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
        filago.NewDashboard("Overview", statsWidget, chartWidget).WithFiltersSchema(filterBP).WithActions(exportAction),
        filago.NewPage("billing", "Billing").ClusterSlug("settings").WithSchema(formBP).InitialState(loadFn).OnSubmit(saveFn).WithActions(syncAction).HeaderWidgets(w1).FooterWidgets(w2),
    ).
    Resources(filago.BindResource(&OrderResource{Repo: orderRepo})).
    Plugins(&MyPlugin{}).
    RenderHook("panels::topbar.end", hookFn).
    Login().Registration().PasswordReset().EmailVerification().Profile().MFA()

filago.WithLaravelAuth[User](p, filago.LaravelAuthConfig[User]{
    TOTPIssuer: "Acme Ops",
    MFAStore:   filago.NewMemoryMFAStore(),
}) // or p.WithAuthProvider(customProvider) / p.UserResolver(fn)

// First-class Laravel Go installation (mounts routes, channels, migrations, action.Jobs(), schedule):
laravel.Options{
    Packages: []laravel.Package{
        filago.Package(p).WithCommands(commands.All(stager)...),
    },
}
```

### Resource & Relation Extensions
- Resource extension interfaces: `NamedResource`, `ClusteredResource`, `NestedResource` + `ParentScopedResource`, `SingularResource`, `ModalResource`, `GlobalSearchableResource[T]`, `ActionableResource[T]`, `RecordTitleResource[T]`, `RecordSubNavigationResource[T]`, `FormSubActionsResource`, `ReplicableResource` + `ReplicateMutator[T]`.
- Interactive `RelationManager[Parent, Child]`: `RelationKey`, `Label`, `Kind`, `ForeignKey`, `Repo`, `ForParent`, `BuildTable`, `Form`, `Infolist`, `PivotSchema`, `Actions`, `CanView`/`CanCreate`/`CanEdit`/`CanDelete`/`CanAttach`/`CanDetach`/`CanAssociate`/`CanDissociate`, `AttachFn`/`DetachFn`/`AssociateFn`/`DissociateFn`, `SearchAttachableOptions`. Wrap via `filago.BindRelationManager(rm)`.

## Data Repositories (`data` & `data/laravelgo`)

```go
repo := laravelgo.New(laravelgo.Config[Order]{
    KeyOf:            func(o Order) string { return strconv.FormatInt(o.ID, 10) },
    TenantColumn:     "tenant_id",
    SoftDeleteColumn: "deleted_at",
    SearchColumns:    []string{"number", "status"},
    TabScopes: map[string]func(*model.Builder[Order]) *model.Builder[Order]{
        "unpaid": func(q *model.Builder[Order]) *model.Builder[Order] { return q.WhereEq("status", "pending") },
    },
})

relRepo := laravelgo.NewRelated[Order, LineItem](laravelgo.RelatedConfig[Order, LineItem]{
    Relation: "line_items",
}) // Call relRepo.ForParent(order) per request; implements Repository, TrashedFinder, PivotRepository, AssociateRepository
```

- Helpers: `data.TrashedFinder[T]`, `data.PivotRepository[Parent, Child]`, `data.AssociateRepository[Parent, Child]`, `data.RelationAggregate`, `data.FindIncludingTrashed`, `data.IsRecordTrashed`, `data.CollectMatchingKeys`, `laravelgo.UniqueCheck[T]`, `laravelgo.ExistsCheck[T]`.
- Filter operators (20 + nested AND/OR groups): `eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `not_contains`, `starts_with`, `ends_with`, `in`, `not_in`, `null`, `not_null`, `between`, `date_eq`, `date_gt`, `date_lt`, `is_true`, `is_false`.

## Unified Schemas (`schema`)

- **Layouts & Primes:** `Grid`, `Section` (`Aside`, `Compact`, `Contained`, `Collapsible`, `HeaderActions`, `FooterActions`, `Relationship`), `Tabs` (`ActiveTab`, `PersistTabInQueryString`) + `Tab` (`Badge`, `BadgeFn`), `Wizard` (`StartOnStep`, `Skippable`, `PersistStepInQueryString`, `SubmitAction`, `ValidateWizardStepByID`) + `WizardStep`, `Fieldset`, `Split`, `Flex`, `Group`, `Callout`, `EmptyState`, `TextPrime`, `ImagePrime`, `IconPrime`, `UnorderedListPrime`, `EmbeddedActions`. Duplicate IDs auto-deduplicate (`_2`, `_3`, …).
- **Fields (22):** `TextInput`, `Textarea`, `HiddenField`, `Slider`, `ColorPicker`, `CodeEditor`, `Select` (`CreateOptionAction`, `EditOptionAction`, `GetSearchResultsUsing`), `Checkbox`, `CheckboxList`, `Toggle`, `ToggleButtons`, `Radio`, `DateTimePicker`, `DatePicker`, `TimePicker`, `RichEditor`, `MarkdownEditor`, `FileUpload` (`AcceptedFileTypes`, `MaxSizeKB`, `ImageEditor`, `Disk`, `Directory`), `Repeater`, `BuilderField` + `BuilderBlock`, `TagsInput`, `KeyValue`.
- **Field Lifecycle:** `FormatStateUsing`, `DehydrateStateUsing`, `Dehydrated`, `DehydratedFn`, `Saved`, `Live`, `LiveOnBlur`, `LiveDebounce`, `AfterStateUpdated`.
- **Uploads:** `NewDiskUploadStager(disk, secret, opts...)` (MIME byte sniffing), `UploadInspector`, `CommitUploads` (recursive across sections, relationship prefixes, repeaters, and builder blocks).
- **Entries (Infolists):** `TextEntry` (`Badge`, `Copyable`, `Money`, `Numeric`, `DateTime`, `Since`, `Limit`, `Words`, `Weight`, `HTML`, `Markdown`, `Bulleted`, `ListWithLineBreaks`), `IconEntry`, `ImageEntry`, `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry` (per-item evaluation), `CustomEntry`.
- **Rules (35):** `Required`, `MinLength`, `MaxLength`, `Email`, `URL`, `Regex`, `Numeric`, `Integer`, `Boolean`, `Min`, `Max`, `Between`, `Alpha`, `AlphaNum`, `UUID`, `IP`, `JSON`, `StartsWith`, `EndsWith`, `In`, `NotIn`, `Distinct`, `Confirmed`, `Same`, `Different`, `RequiredIf`, `RequiredUnless`, `RequiredWith`, `RequiredWithout`, `After`, `AfterOrEqual`, `Before`, `BeforeOrEqual`, `Unique(ignoreRecord, scopedToTenant, fn)`, `Exists(scopedToTenant, fn)`, `Custom(fn)`.
- **Context:** `ec.Get(path)`, `ec.Set(path, val)` (supports `../` parent paths via `ec.Parent`), `schema.RecordAs[T](ec)`.

## Tables (`table`)

- **Columns:** `TextColumn`, `IconColumn`, `ImageColumn`, `ColorColumn`, `CustomColumn`, layout columns (`SplitColumns`, `StackColumns`, `PanelColumn`), inline editable (`SelectColumn`, `ToggleColumn`, `TextInputColumn`, `CheckboxColumn`). Relation aggregates: `.Counts`, `.Exists`, `.SumRelation`, `.AvgRelation`, `.MinRelation`, `.MaxRelation`.
- **Filters:** `NewFilter`, `SelectFilter`, `TernaryFilter` (`.Nullable()`), `TrashedFilter`, `FormFilter`, `DateRangeFilter`, `QueryBuilderFilter` + typed constraints (`TextConstraint`, `NumberConstraint`, `BooleanConstraint`, `DateConstraint`, `SelectConstraint`).
- **Builder & Execution:** `EmptyState`, `RecordURL`, `RecordAction`, `Poll`, `Striped`, `DeferFilters`, `DeferLoading`, `SelectAllAcrossPages`, `DeselectAfterBulk`, `EagerLoad`, `CardGrid`, `Reorderable`, `Groups`, `Tabs`, `PersistSession` (`HiddenColumns`, `ResetSession`, selective `MergeSessionPreferences`), `ExecuteWithRecords`, `bp.BuildQuerySpec`.
- **Summaries:** `Sum`, `Average`, `Count`, `Range`.

## Actions (`action`)

- **Core:** `action.New(name)`, `action.ActionGroup(...)`, `AsRow()` / `AsHeader()` / `AsBulk()`, `WithDisabled`, `WithBadge`, `WithBadgeColor`, `WithModalIcon`, `WithStickyModalHeader`, `WithStickyModalFooter`, `WithExtraModalFooterActions`, `RequiresPasswordConfirmation`, `ChunkSelectedRecords`, `Submit` / `SubmitWithOptions(act, ec, req, SubmitOptions{CommitUploads, ResolveBulkKeys})`.
- **Outcomes:** `action.Close()`, `action.Halt()`, `action.PushModal(frame)`, `action.Redirect(url)`, `action.Reload(props...)`, `action.Download(url)`.
- **Import / Export & Queue Jobs:** `ExportCSV`, `ImportCSV`, `ImportCSVWithMapping`, `ExtractColumnMap`, `SampleCSV`, `WriteFailedRowsCSV`, `ExportAction`, `ExportActionWithColumns`, `ImportAction`, `ImportActionWithMapping`, `ReverbProgressReporter`, `Jobs()`, `ExportJob`, `ImportJob`, `RegisterExportJobHandler`, `RegisterImportJobHandler`, `DispatchExportJob`, `DispatchImportJob`, `CreateExportRecord`/`UpdateExportRecord`/`FindExport`/`ListExports`, `CreateImportRecord`/`UpdateImportRecord`/`FindImport`/`ListImports`.

## Widgets & Notifications (`widget`, `notify`)

- `widget.NewStatsOverview`, `widget.NewChart`, `widget.NewTableWidget[T]` (`.WithPollInterval`), `widget.NewCustom` (`.WithPollInterval`), `widget.EvaluateAll`, `widget.BuildInertiaProps`, `widget.BuildInertiaPropsWithLive`.
- `notify.Success/Info/Warning/Danger`, `notify.NewLaravelBroadcaster()`, `notify.FlashNotifications`, `notify.ListDatabase`, `notify.CountUnread`, `notify.MarkRead`, `notify.MarkAllRead`, `notify.DeleteDatabase`, `notify.ClearDatabase`, `notify.BroadcastResourceChanged`, `notify.Migrations()`.

## Wire v1.0 Sub-Protocol Endpoints (`wire`, `router.go`)

- `/_search`, `/_schema/evaluate`, `/_schema/options`, `/_schema/validate-step`, `/_table/cell`, `/_table/reorder`, `/_relation/table`, `/_action/mount`, `/_action/submit`, `/_uploads/stage`, `/_uploads/preview/{token}`, `DELETE /_uploads/{token}`, `/_exports/download`, `/_imports/failed`, `GET/DELETE /_notifications`, `POST /_notifications/read`, `DELETE /_notifications/{id}`.

## Testing (`filagotest`)

- `ft := filagotest.New(t, panel, filagotest.WithSQLite(), filagotest.WithMigrations()).ActingAs(user).Tenant("acme")`
- Methods: `Login`, `Logout`, `Visit`, `VisitProfile`, `VisitResource`, `VisitCreate`, `VisitView`, `VisitEdit`, `StoreResource`, `UpdateResource`, `DeleteResource`, `GlobalSearch`, `EvaluateSchema`, `ValidateWizardStep`, `FetchRelationTable`, `MutateCell`, `MountAction`, `SubmitAction`, `StageUpload`, `DeleteUpload`.
- Assertions: `AssertTableTotal`, `AssertValidationError`, `AssertActionOutcome`, `AssertNotificationTitle`, `TableToken`, `SchemaToken`.

## Frontend (`@filago/core` & `@filago/react`)

- `@filago/core`: `createFilagoEndpoints`, `csrfHeaders`, `FilagoRouter`, `createDefaultRouter`, `SchemaEvaluatorClient`, `validateWizardStep`, `ActionStackClient` (`patchLayer`), `mutateTableCell`, `reorderTableRows`, `stageUpload`, `deleteStagedUpload`, `subscribeFilagoReverb`, `subscribeChannelEvents`, `safeParseJson`, `extractErrorMessage`, `formatHttpError`.
- `@filago/react`: `createFilagoReactApp({ fields, entries, columns, widgets, pages, icons, hooks, router })`, `FilagoProvider`, `useFilagoRegistry`, `useFilagoRouter`, `FilagoIcon`, `RenderHookSlot`, `QueryBuilderInput`, `buildThemeVariables`, plus all 8 built-in pages (`Filago/Dashboard`, `Filago/ResourceIndex`, `Filago/ResourceForm`, `Filago/ResourceView`, `Filago/Auth`, `Filago/Profile`, `Filago/TenantForm`, `Filago/CustomPage`).
