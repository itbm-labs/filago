# Filago Exact API Cheatsheet

## Panel & Package (`github.com/itbm-labs/filago`)

```go
p := filago.NewPanel("admin").
    SetPath("/admin").
    BrandName("Acme Ops").
    Locale("en-GB", "ltr").
    DatabaseTransactions().
    UnsavedChangesAlerts().
    ContextSigner(security.MustHMACSigner(key)).
    WithUploadStager(stager).
    UserResolver(func(r *web.Request) (filago.PanelUser, bool) { ... }).
    Tenant(tenantProvider).
    Clusters(filago.Cluster{Slug: "settings", Title: "Settings"}).
    Pages(filago.NewPage("billing", "Billing").ClusterSlug("settings")).
    Widgets(statsWidget, chartWidget).
    Resources(filago.BindResource(&OrderResource{Repo: orderRepo})).
    Plugins(&MyPlugin{}).
    RenderHook("panels::topbar.end", hookFn).
    Login().
    MFA()

// First-class Laravel Go installation:
laravel.Options{
    Packages: []laravel.Package{
        filago.Package(p).WithCommands(commands.All(stager)...),
    },
}
```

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
```

- **Nested resources:** implement `ParentResourceSlug() string` and `ParentScopedResource.ParentForeignKey() string`; child queries, create URLs, redirects, and parent authorization are scoped automatically.

## Unified Schemas (`schema`)

- **Layouts:** `Grid`, `Section`, `Tabs`, `Tab`, `Wizard`, `WizardStep`, `Fieldset`, `Split`, `Flex`, `Group`, `Callout`, `EmptyState`, `TextPrime`, `ImagePrime`, `IconPrime`, `UnorderedListPrime`, `EmbeddedActions`.
- **Fields:** `TextInput`, `Textarea`, `HiddenField`, `Slider`, `ColorPicker`, `CodeEditor`, `Select`, `Checkbox`, `CheckboxList`, `Toggle`, `ToggleButtons`, `Radio`, `DateTimePicker`, `DatePicker`, `TimePicker`, `RichEditor`, `MarkdownEditor`, `FileUpload`, `Repeater`, `BuilderField`, `TagsInput`, `KeyValue`.
- **Uploads & repeaters:** `FileUpload` stages via `/_uploads/stage`; resource Store/Update and ActionSubmit commit staged tokens to the field's `Disk`/`Directory` automatically. `Repeater`/`BuilderField` evaluate and validate nested `items.{uuid}.field` state and dehydrate maps back to slices.
- **Entries (Infolists):** `TextEntry`, `IconEntry`, `ImageEntry`, `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry`, `CustomEntry`.
- **Rules:** `Required`, `MinLength`, `MaxLength`, `Email`, `URL`, `Regex`, `Numeric`, `Min`, `Max`, `In`, `Unique(ignoreRecord, scopedToTenant, fn)`, `Exists(scopedToTenant, fn)`, `Custom`.
- **Context:** `ec.Get(path)`, `ec.Set(path, val)`, `schema.RecordAs[T](ec)`.

## Tables (`table`)

- **Columns:** `TextColumn`, `IconColumn`, `ImageColumn`, `ColorColumn`, `CustomColumn`, `SelectColumn`, `ToggleColumn`, `TextInputColumn`, `CheckboxColumn`.
- **Filters:** `NewFilter`, `SelectFilter`, `TernaryFilter`, `TrashedFilter`, `QueryBuilderFilter`.
- **Summaries:** `Sum`, `Average`, `Count`, `Range`.

## Actions (`action`)

- `action.New(name)`, `action.ActionGroup(...)`, `action.ExportAction`, `action.ImportAction`, `action.BulkDeleteAction`.
- Surface registered actions with `.AsRow()` (default), `.AsHeader()`, or `.AsBulk()`; `Resource.Index` injects descriptors automatically.
- Outcomes: `action.Close()`, `action.Halt()`, `action.PushModal(frame)`, `action.Redirect(url)`, `action.Reload(props...)`, `action.Download(url)`.
- Streaming CSV: `action.ExportCSV`, `action.ImportCSV`, `action.ReverbProgressReporter`.

## Widgets & Notifications (`widget`, `notify`)

- `widget.NewStatsOverview`, `widget.NewChart`, `widget.NewTableWidget[T]`, `widget.NewCustom`, `widget.EvaluateAll`, `widget.BuildInertiaProps`.
- `notify.Success/Info/Warning/Danger`, `notify.NewLaravelBroadcaster()`, `notify.BroadcastResourceChanged`, `notify.Migrations()`.

## Testing (`filagotest`)

- `ft := filagotest.New(t, panel).ActingAs(user).Tenant("acme")`
- `ft.VisitResource`, `ft.VisitCreate`, `ft.VisitView`, `ft.VisitEdit`, `ft.StoreResource`, `ft.UpdateResource`, `ft.DeleteResource`, `ft.GlobalSearch`, `ft.EvaluateSchema`, `ft.MutateCell`, `ft.MountAction`, `ft.SubmitAction`, `ft.StageUpload`.
- Assertions: `AssertTableTotal`, `AssertValidationError`, `AssertActionOutcome`, `AssertNotificationTitle`, `TableToken`, `SchemaToken`.

## Frontend (`@filago/core` & `@filago/react`)

- `createFilagoReactApp({ fields, columns, widgets, pages, hooks })`
- `SchemaEvaluatorClient`, `ActionStackClient`, `mutateTableCell`, `reorderTableRows`, `stageUpload`, `subscribeFilagoReverb`.
