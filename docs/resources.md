# Resources, Policies & Relationships

## Defining a Generic `Resource[T]`

Embed `filago.BaseResource[T]` to inherit sensible defaults and implement `Slug()`, `Repository()`, `Form()`, `Table()`, and optionally `Infolist()`:

```go
type OrderResource struct {
	filago.BaseResource[Order]
	Repo data.Repository[Order]
}

func (r *OrderResource) Slug() string                       { return "orders" }
func (r *OrderResource) Repository() data.Repository[Order] { return r.Repo }
```

Register on a Panel via `filago.BindResource(&OrderResource{Repo: repo})`.

## Optional Extension Interfaces

Implement any of these interfaces on your Resource struct to opt into additional features:

- **`filago.NamedResource`**: `NavLabel()`, `NavIcon()`, `NavGroup()`, `NavSort()`, `NavBadge(ctx)`.
- **`filago.LabelledResource`**: gives the singular and plural name of the resource, for titles, buttons, and messages. Without it, Filago derives the names from the slug.
- **`filago.ClusteredResource`**: `ClusterSlug() string` — mounts under `/{panel}/{cluster}/{slug}` with secondary sub-navigation.
- **`filago.NestedResource`**: `ParentResourceSlug() string` — mounts under `/{panel}/{parent}/{parentRecord}/{slug}`. Implement `filago.ParentScopedResource` with `ParentForeignKey() string` to scope child queries and URLs to the active parent; parent authorization runs before the child handler. Context tokens contain the signed parent key, so reactive forms, inline cells, reordering, and actions stay limited to the same parent.
- **`filago.SingularResource`**: `Singular() bool`, `SingularRecordKey(ctx)` — single-record resource (View/Edit/Update without Index).
- **`filago.ModalResource`**: `SimpleModalMode() bool` — runs Create, Edit, and View inside lazy Action modals over the Index table.
- **`filago.GlobalSearchableResource[T]`**: `GlobalSearchTitle(T)`, `GlobalSearchDetails(T)` — customizes `Cmd+K` hits. Pair with optional **`filago.GloballySearchableAttributesResource`** (`GloballySearchableAttributes() []string`), **`filago.GlobalSearchURLResource[T]`** (`GlobalSearchURL(record T, baseURL string) string`), and **`filago.GlobalSearchActionsResource[T]`** (`GlobalSearchActions(ctx, record T) []wire.ActionDescriptor`) for custom searchable attributes, destination URLs, and inline result actions.
- **`filago.RecordTitleResource[T]`**: `RecordTitle(record T) string` — supplies a human-readable record title for breadcrumbs and page headers.
- **`filago.RecordSubNavigationResource[T]`**: `RecordSubNavigation(ctx, record T, baseURL string) []wire.NavItem` — renders per-record sub-navigation on View and Edit pages (positioned via `Panel.SubNavigationPosition("start" | "end" | "top")`).
- **`filago.ActionableResource`**: `Actions() []*action.Action` — registers actions surfaced automatically in table rows by default. Call `.AsHeader()` or `.AsBulk()` to surface an action in the header or bulk toolbar; `.AsRow()` is the default. The menu shows View and Edit first, then your actions in the order of `Actions()`, then the delete actions.
- **`filago.FormSubActionsResource`**: `FormSubActions() map[string]*action.Action` — registers field affix/embedded sub-actions (such as Select `CreateOptionAction` / `EditOptionAction`) usable on Create and Edit pages as well as inside modals.
- **`filago.ReplicableResource`** & **`filago.ReplicateMutator[T]`**: return `true` from `Replicable()` to enable the built-in `ReplicateAction`; optionally implement `MutateRecordBeforeReplicate(ctx, *T) error` to customize cloned fields before persistence.

## Soft Deletes & Trashed Records

Repositories implementing `data.TrashedFinder[T]` (both `data/laravelgo.Repository[T]` when `SoftDeleteColumn` is set and `data.MemoryRepository[T]` when `SoftDelete: true`) integrate automatically with:
- `table.TrashedFilter()` (`without`, `with`, `only`).
- `TableRow.Trashed` visual state and built-in `Restore` / `ForceDelete` row actions guarded by `ResourcePolicy[T].Restore` and `ForceDelete`, plus `action.BulkRestoreAction` and `action.BulkForceDeleteAction` for bulk toolbar workflows.
- `SoftDeletes() bool` of `data.TrashedFinder[T]` reports if the repository moves deleted records to the trash. Restore and Force delete appear only when it returns `true`.
- `data.FindIncludingTrashed` and `data.IsRecordTrashed` so sub-protocol evaluations and restore flows can inspect trashed records cleanly.

## Lifecycle Hooks (`LifecycleHooks[T]`)

Override `Hooks() filago.LifecycleHooks[T]` to intercept any CRUD stage:
- `MutateFormDataBeforeFill`
- `MutateFormDataBeforeCreate`, `BeforeCreate`, `AfterCreate`
- `MutateFormDataBeforeSave`, `BeforeSave`, `AfterSave`
- `BeforeDelete`, `AfterDelete`

Enable `panel.DatabaseTransactions()` to automatically wrap `Store`, `Update`, and `Delete` inside `go.laravel.com/db.Transaction`.

## Authorization & Policies (`ResourcePolicy[T]`)

Override `Policy() filago.ResourcePolicy[T]` (`ViewAny`, `View`, `Create`, `Update`, `Delete`, `Restore`, `ForceDelete`, `Reorder`), or wrap Laravel Go `auth.Ability[U]` functions with `filago.AbilityPolicy[User, Order]`.

For production panels, enable `panel.StrictAuthorization(true)` so any resource that does not override `Policy()` defaults to `filago.DenyAllPolicy[T]{}` instead of `filago.AllowAllPolicy[T]{}`. A bulk action drops the keys of unknown records and of records of another tenant or parent. It is refused when the user has no permission for one of the records. `filago.AbilityPolicy` denies each ability that has no function.

## Interactive Relation Managers (`RelationManager[Parent, Child]`)

Return `[]filago.RegisteredRelationManager` from `RelationManagers()` using `filago.BindRelationManager`. Relation Managers support full modal CRUD (`Form`, `Infolist`), pivot & association workflows (`PivotSchema`, `AttachFn`/`DetachFn`, `AssociateFn`/`DissociateFn`, `SearchAttachableOptions`), built-in `DetachBulkAction` and `DissociateBulkAction`, custom `Actions`, inline cell editing, drag-and-drop reordering, and live table queries over `GET /{panel}/_relation/table` (requiring a signed parent-bound `context_token`):

```go
relRepo := laravelgo.NewRelated[Order, LineItem](laravelgo.RelatedConfig[Order, LineItem]{
	Relation:         "line_items",
	SoftDeleteColumn: "deleted_at",
	SearchColumns:    []string{"sku"},
})

filago.BindRelationManager(filago.RelationManager[Order, LineItem]{
	RelationKey: "line_items",
	Label:       "Line Items",
	Kind:        "has_many", // has_many | has_many_through | belongs_to_many | morph_many | morph_to_many
	ForeignKey:  "order_id",
	ForParent:   func(o Order) data.Repository[LineItem] { return relRepo.ForParent(o) },
	BuildTable: func(b *table.Builder[LineItem]) *table.Blueprint {
		return b.Columns(table.TextColumn("sku").Sortable().Searchable()).Build()
	},
	Form: func(b *schema.Builder[LineItem]) *schema.Blueprint {
		return b.Components(schema.TextInput("sku").Required()).Build()
	},
	Infolist: func(b *schema.Builder[LineItem]) *schema.Blueprint {
		return b.Components(schema.TextEntry("sku")).Build()
	},
})
```

For `belongs_to_many` / `morph_to_many` relations, `laravelgo.NewRelated` also implements `data.PivotRepository[Parent, Child]` (`Attach`, `Detach`, `Sync`); for `has_many` / `morph_many`, it implements `data.AssociateRepository[Parent, Child]` (`Associate`, `Dissociate`). When `AttachFn`/`DetachFn`/`AssociateFn`/`DissociateFn` are omitted, Filago wires them automatically when the repository satisfies those interfaces. When write authorization callbacks (`CanCreate`, `CanEdit`, `CanDelete`, `CanAttach`, `CanDetach`, `CanAssociate`, `CanDissociate`) are nil, Filago defaults them to the parent resource's `Update` policy (`filago.ParentCanUpdate(ctx)`).

A record of a relation table that is associated or attached must exist in the active tenant. Relation tables use the same table, action, and policy rules as resources.

Authorized Relation Managers render as interactive tabbed sub-tables on `Filago/ResourceView` and `Filago/ResourceForm` (edit mode).

## Custom Pages & Dashboards (`page.go`)

Build custom Inertia pages with `filago.NewPage(slug, title)` (`*filago.CustomPageBuilder`):

```go
settingsPage := filago.NewPage("billing-settings", "Billing Settings").
	Group("Settings").
	Icon("heroicon-o-credit-card").
	WithSchema(billingSchema).
	InitialState(loadBillingState).
	OnSubmit(saveBillingState).
	WithActions(syncInvoicesAction).
	HeaderWidgets(billingStatsWidget).
	FooterWidgets(recentChargesWidget)
```

- Calling `.WithSchema(bp)` and `.OnSubmit(fn)` automatically mounts `POST {base}/{slug}`, evaluates reactive `/_schema/evaluate` calls, validates input, commits staged uploads, and handles 422 errors (`filago.FormPage` / `filago.PageSchemaResolver`). `InitialState` also supplies the saved values to the live fields of the page. To show an error from `OnSubmit` to the user, return `web.Errorf(422, "…")`.
- Calling `.WithActions(...)` exposes lazy header/modal actions resolved through `/_action/mount` and `/_action/submit` (`filago.ActionablePage`).
- `filago.NewDashboard(title, widgets...)` also supports `.WithFiltersSchema(bp)`, `.WithActions(acts...)`, `.WithCanAccess(fn)` (enforced on both `GET` and `POST`), and `.WithSlug(slug)`.

## ListRecords Tabs & Resource Widgets

- Override `Tabs() []table.Tab[T]` to expose filter tabs synced via `?tab=...`.
- The default tab applies its filter also when the URL has no `tab` parameter.
- Override `HeaderWidgets(page string)` and `FooterWidgets(page string)` (`"index"`, `"view"`) to attach widgets directly to resource pages.

## URLs and Validation at Boot

- Record keys in URLs are escaped, so a key can contain `/` or spaces.
- `Boot()` reports an error when two pages or resources have the same URL, when a nested resource has an unknown parent, or when a cluster does not exist.
- The URL of the panel without a tenant opens the first tenant of the user, or the registration page when the user has no tenant.
- `filago.CurrentPanelURL(ctx)` returns the URL of the panel with the active tenant. Use it to make links in jobs and notifications.
