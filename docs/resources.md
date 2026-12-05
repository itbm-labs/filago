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
- **`filago.ClusteredResource`**: `ClusterSlug() string` — mounts under `/{panel}/{cluster}/{slug}` with secondary sub-navigation.
- **`filago.NestedResource`**: `ParentResourceSlug() string` — mounts under `/{panel}/{parent}/{parentRecord}/{slug}`. Implement `filago.ParentScopedResource` with `ParentForeignKey() string` to scope child queries and URLs to the active parent; parent authorization runs before the child handler.
- **`filago.SingularResource`**: `Singular() bool`, `SingularRecordKey(ctx)` — single-record resource (View/Edit/Update without Index).
- **`filago.ModalResource`**: `SimpleModalMode() bool` — runs Create and Edit inside lazy Action modals over the Index table.
- **`filago.GlobalSearchableResource[T]`**: `GlobalSearchTitle(T)`, `GlobalSearchDetails(T)` — customizes `Cmd+K` hits.
- **`filago.ActionableResource[T]`**: `Actions() []*action.Action` — registers actions surfaced automatically in table rows by default. Call `.AsHeader()` or `.AsBulk()` to surface an action in the header or bulk toolbar; `.AsRow()` is the default.

## Lifecycle Hooks (`LifecycleHooks[T]`)

Override `Hooks() filago.LifecycleHooks[T]` to intercept any CRUD stage:
- `MutateFormDataBeforeFill`
- `MutateFormDataBeforeCreate`, `BeforeCreate`, `AfterCreate`
- `MutateFormDataBeforeSave`, `BeforeSave`, `AfterSave`
- `BeforeDelete`, `AfterDelete`

Enable `panel.DatabaseTransactions()` to automatically wrap `Store`, `Update`, and `Delete` inside `go.laravel.com/db.Transaction`.

## Authorization & Policies (`ResourcePolicy[T]`)

Override `Policy() filago.ResourcePolicy[T]` (`ViewAny`, `View`, `Create`, `Update`, `Delete`, `Restore`, `ForceDelete`, `Reorder`), or wrap Laravel Go `auth.Ability[U]` functions with `filago.AbilityPolicy[User, Order]`.

## Relation Managers (`RelationManager[Parent, Child]`)

Return `[]filago.RegisteredRelationManager` from `RelationManagers()` using `filago.BindRelationManager`:

```go
filago.BindRelationManager(filago.RelationManager[Order, LineItem]{
	RelationKey: "line_items",
	Label:       "Line Items",
	Kind:        "has_many", // has_many | has_many_through | belongs_to_many | morph_many | morph_to_many
	ForeignKey:  "order_id",
	Repo:        lineItemRepo,
	BuildTable: func(b *table.Builder[LineItem]) *table.Blueprint {
		return b.Columns(table.TextColumn("sku").Sortable()).Build()
	},
})
```

Authorized Relation Managers render as tabbed sub-tables on `Filago/ResourceView` and `Filago/ResourceForm` (edit mode).

## ListRecords Tabs & Resource Widgets

- Override `Tabs() []table.Tab[T]` to expose filter tabs synced via `?tab=...`.
- Override `HeaderWidgets(page string)` and `FooterWidgets(page string)` (`"index"`, `"view"`) to attach widgets directly to resource pages.
