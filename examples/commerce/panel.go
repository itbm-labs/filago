// Package commerce demonstrates a complete multi-tenant Filago admin panel
// for Official Laravel Go featuring Resources, Enums, Reactive Forms, Infolists,
// RelationManagers, Clusters, Widgets, Plugins, and Inline Editable Tables.
package commerce

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// OrderStatus demonstrates Filago's automatic enum label/color/icon detection.
type OrderStatus string

const (
	StatusPending  OrderStatus = "pending"
	StatusPaid     OrderStatus = "paid"
	StatusRefunded OrderStatus = "refunded"
)

func (s OrderStatus) Label() string {
	switch s {
	case StatusPaid:
		return "Paid"
	case StatusRefunded:
		return "Refunded"
	default:
		return "Pending"
	}
}

func (s OrderStatus) Color() string {
	switch s {
	case StatusPaid:
		return "success"
	case StatusRefunded:
		return "danger"
	default:
		return "warning"
	}
}

func (s OrderStatus) Icon() string {
	switch s {
	case StatusPaid:
		return "heroicon-o-check-circle"
	case StatusRefunded:
		return "heroicon-o-arrow-uturn-left"
	default:
		return "heroicon-o-clock"
	}
}

// Domain records.
type Order struct {
	ID          string      `json:"id"`
	TenantID    string      `json:"tenant_id"`
	Number      string      `json:"number"`
	CustomerID  string      `json:"customer_id"`
	Status      OrderStatus `json:"status"`
	IsTaxExempt bool        `json:"is_tax_exempt"`
	VATNumber   string      `json:"vat_number"`
	TotalCents  int64       `json:"total_cents"`
}

type LineItem struct {
	ID             string `json:"id"`
	OrderID        string `json:"order_id"`
	SKU            string `json:"sku"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type Customer struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
}

// OrderResource defines full CRUD, ListRecords tabs, reactive forms, infolists,
// inline status editing, a LineItems RelationManager, and a lazy Refund Action.
type OrderResource struct {
	filago.BaseResource[Order]
	Orders    data.Repository[Order]
	LineItems data.Repository[LineItem]
}

func (r *OrderResource) Slug() string                       { return "orders" }
func (r *OrderResource) Repository() data.Repository[Order] { return r.Orders }
func (r *OrderResource) NavLabel() string                   { return "Orders" }
func (r *OrderResource) NavIcon() string                    { return "heroicon-o-shopping-bag" }
func (r *OrderResource) NavGroup() string                   { return "Commerce" }
func (r *OrderResource) NavSort() int                       { return 10 }
func (r *OrderResource) NavBadge(_ context.Context) *wire.NavBadge {
	return &wire.NavBadge{Label: "Live", Color: "primary", Live: true}
}

func (r *OrderResource) GlobalSearchTitle(o Order) string { return o.Number }
func (r *OrderResource) GlobalSearchDetails(o Order) map[string]string {
	return map[string]string{
		"Status": o.Status.Label(),
		"Total":  fmt.Sprintf("£%.2f", float64(o.TotalCents)/100),
	}
}

func (r *OrderResource) Tabs() []table.Tab[Order] {
	return []table.Tab[Order]{
		{Key: "all", Label: "All Orders"},
		{Key: "unpaid", Label: "Unpaid", Color: "warning"},
		{Key: "paid", Label: "Paid", Color: "success"},
	}
}

func (r *OrderResource) Form(b *schema.Builder[Order]) *schema.Blueprint {
	return b.Components(
		schema.Section("Order Details",
			schema.TextInput("number").Label("Order #").Required(),
			schema.Select("status").Options(schema.OptionsFromEnums(StatusPending, StatusPaid, StatusRefunded)...).Required(),
			schema.TextInput("total_cents").Label("Total (pence)").Numeric().Required(),
			schema.Toggle("is_tax_exempt").Label("Tax Exempt").Live().
				AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
					if b, ok := newVal.(bool); ok && b && ec.Get("vat_number") == "" {
						ec.Set("vat_number", "GB999999973")
					}
					return nil
				}),
			schema.TextInput("vat_number").Label("VAT Number").Prefix("GB").
				VisibleFn(func(ec *schema.EvalContext) bool {
					v, _ := ec.Get("is_tax_exempt").(bool)
					return v
				}).
				RequiredFn(func(ec *schema.EvalContext) bool {
					v, _ := ec.Get("is_tax_exempt").(bool)
					return v
				}),
		).ColumnsCount(2),
	).Build()
}

func (r *OrderResource) Infolist(b *schema.Builder[Order]) *schema.Blueprint {
	return b.Components(
		schema.Section("Order Summary",
			schema.TextEntry("number").Label("Order #").Copyable(),
			schema.TextEntry("status").Badge(),
			schema.TextEntry("total_cents").Label("Total").Money("£", 100),
			schema.IconEntry("is_tax_exempt").Label("Tax Exempt").Boolean(),
		).ColumnsCount(2),
	).Build()
}

func (r *OrderResource) Table(b *table.Builder[Order]) *table.Blueprint {
	return b.
		PersistSession(true).
		DefaultSort("number", "desc").
		Columns(
			table.TextColumn("number").Label("Order #").Sortable().Searchable().Copyable(),
			table.SelectColumn("status").Label("Status").Sortable().
				Options(schema.OptionsFromEnums(StatusPending, StatusPaid, StatusRefunded)...).
				ValidateCell(func(rec any, newVal any) error {
					ord := rec.(Order)
					if fmt.Sprint(newVal) == string(StatusPaid) && ord.TotalCents <= 0 {
						return errors.New("Cannot mark a zero-total order as paid.")
					}
					return nil
				}),
			table.TextColumn("total_cents").Label("Total").Sortable().Money("£", 100).
				Summarize(table.Sum().Label("Revenue").Money("£", 100)),
		).
		Filters(
			table.SelectFilter("status", schema.OptionsFromEnums(StatusPending, StatusPaid, StatusRefunded)...),
		).
		RowActions(func(_ context.Context, _ Order, key string) []wire.ActionDescriptor {
			return []wire.ActionDescriptor{
				{Name: "view", Label: "View", URL: "/admin/orders/" + key, OpensModal: false},
				{Name: "refund", Label: "Refund", Color: "danger", OpensModal: true},
			}
		}).
		Build()
}

func (r *OrderResource) RelationManagers() []filago.RegisteredRelationManager {
	if r.LineItems == nil {
		return nil
	}
	return []filago.RegisteredRelationManager{
		filago.BindRelationManager(filago.RelationManager[Order, LineItem]{
			RelationKey: "line_items",
			Label:       "Line Items",
			Kind:        "has_many",
			ForeignKey:  "order_id",
			Repo:        r.LineItems,
			BuildTable: func(b *table.Builder[LineItem]) *table.Blueprint {
				return b.Columns(
					table.TextColumn("sku").Label("SKU").Sortable().Searchable(),
					table.TextColumn("quantity").Label("Qty"),
					table.TextColumn("unit_price_cents").Label("Unit Price").Money("£", 100),
				).Build()
			},
		}),
	}
}

func (r *OrderResource) Actions() []*action.Action {
	return []*action.Action{
		action.New("refund").
			WithLabel("Refund Order").
			WithColor("danger").
			WithSchema(schema.NewBlueprint(
				schema.Textarea("reason").Label("Refund Reason").Required(),
			)).
			WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
				ord, err := r.Orders.Find(ec.Ctx, ec.RecordKey, ec.TenantID)
				if err != nil {
					return action.Halt(), err
				}
				ord.Status = StatusRefunded
				if err := r.Orders.Update(ec.Ctx, &ord); err != nil {
					return action.Halt(), err
				}
				return action.Close().WithReload("table").WithNotification(
					notify.Success("Order refunded").Body(fmt.Sprint(formData["reason"])).Build(),
				), nil
			}),
	}
}

// CustomerResource demonstrates Simple (Modal) Resource mode over the Index table.
type CustomerResource struct {
	filago.BaseResource[Customer]
	Repo data.Repository[Customer]
}

func (r *CustomerResource) Slug() string                          { return "customers" }
func (r *CustomerResource) Repository() data.Repository[Customer] { return r.Repo }
func (r *CustomerResource) SimpleModalMode() bool                 { return true }
func (r *CustomerResource) NavLabel() string                      { return "Customers" }
func (r *CustomerResource) NavGroup() string                      { return "Commerce" }
func (r *CustomerResource) NavIcon() string                       { return "heroicon-o-users" }
func (r *CustomerResource) NavSort() int                          { return 20 }
func (r *CustomerResource) NavBadge(context.Context) *wire.NavBadge {
	return nil
}

func (r *CustomerResource) Form(b *schema.Builder[Customer]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("name").Required(),
		schema.TextInput("email").Email().Required(),
	).Build()
}

func (r *CustomerResource) Table(b *table.Builder[Customer]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("name").Sortable().Searchable(),
		table.TextColumn("email").Searchable().Copyable(),
	).Build()
}

// EnvironmentBannerPlugin demonstrates extending a Panel via the Plugin API.
type EnvironmentBannerPlugin struct {
	Env string
}

func (*EnvironmentBannerPlugin) ID() string { return "commerce-env-banner" }
func (p *EnvironmentBannerPlugin) Register(panel *filago.Panel) error {
	panel.RenderHook("panels::topbar.end", func(context.Context) (wire.RenderHookEntry, bool) {
		return wire.RenderHookEntry{
			Component: "EnvironmentBadge",
			Props:     map[string]any{"env": p.Env},
		}, true
	})
	return nil
}
func (*EnvironmentBannerPlugin) Boot(*filago.Panel) error { return nil }

// NewAdminPanel wires together the complete example Filago Commerce Panel.
func NewAdminPanel(
	orders data.Repository[Order],
	lineItems data.Repository[LineItem],
	customers data.Repository[Customer],
) *filago.Panel {
	billingPage := filago.NewPage("billing", "Billing Settings").
		ClusterSlug("settings").
		Icon("heroicon-o-credit-card").
		Props(func(_ *web.Request) (inertia.Props, error) {
			return inertia.Props{"plan": "Enterprise"}, nil
		})

	return filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Commerce").
		Locale("en-GB", "ltr").
		DatabaseTransactions().
		UnsavedChangesAlerts().
		Login().
		MFA().
		Clusters(filago.Cluster{
			Slug:  "settings",
			Title: "Settings",
			Icon:  "heroicon-o-cog-6-tooth",
			Sort:  100,
		}).
		Pages(billingPage).
		Widgets(
			widget.NewStatsOverview("commerce_kpis", func(ctx context.Context, filters map[string]any) ([]wire.StatItem, error) {
				tid, _ := filters["tenant_id"].(string)
				res, err := orders.Paginate(ctx, data.QuerySpec{TenantID: tid, Page: 1, PerPage: 1}, []data.AggregateRequest{
					{Column: "total_cents", Func: "sum"},
				})
				if err != nil {
					return nil, err
				}
				var revenue float64
				if res.Summaries != nil && res.Summaries["total_cents"] != nil {
					revenue, _ = res.Summaries["total_cents"]["sum"].(float64)
				}
				return []wire.StatItem{
					widget.Stat("Total Orders", fmt.Sprintf("%d", res.Total)),
					widget.Stat("Gross Revenue", fmt.Sprintf("£%.2f", revenue/100)),
				}, nil
			}).WithSort(1),
		).
		Resources(
			filago.BindResource(&OrderResource{Orders: orders, LineItems: lineItems}),
			filago.BindResource(&CustomerResource{Repo: customers}),
		).
		Plugins(&EnvironmentBannerPlugin{Env: "staging"})
}

// Workspace represents a tenant workspace in the multi-tenant commerce example.
type Workspace struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (w Workspace) TenantID() string   { return w.ID }
func (w Workspace) TenantSlug() string { return w.Slug }
func (w Workspace) TenantName() string { return w.Name }

// WorkspaceTenantProvider resolves path-prefixed workspaces (/admin/{tenant}/...)
// and enforces per-user membership checks.
type WorkspaceTenantProvider struct {
	Workspaces map[string]Workspace // keyed by slug
	Members    map[string][]string  // userID -> allowed workspace IDs
}

func (*WorkspaceTenantProvider) SlugParam() string { return "tenant" }

func (p *WorkspaceTenantProvider) ResolveTenant(r *web.Request) (filago.Tenant, error) {
	slug := r.PathValue("tenant")
	w, ok := p.Workspaces[slug]
	if !ok {
		return nil, data.ErrNotFound
	}
	return w, nil
}

func (p *WorkspaceTenantProvider) UserTenants(_ context.Context, user filago.PanelUser) ([]filago.Tenant, error) {
	if user == nil {
		return nil, nil
	}
	allowed := make(map[string]struct{})
	for _, id := range p.Members[user.FilagoID()] {
		allowed[id] = struct{}{}
	}
	var out []filago.Tenant
	for _, w := range p.Workspaces {
		if _, ok := allowed[w.ID]; ok {
			out = append(out, w)
		}
	}
	return out, nil
}

func (p *WorkspaceTenantProvider) CanAccessTenant(_ context.Context, user filago.PanelUser, tenantID string) bool {
	if user == nil {
		return false
	}
	for _, id := range p.Members[user.FilagoID()] {
		if id == tenantID {
			return true
		}
	}
	return false
}

// NewMultiTenantAdminPanel wires the Commerce example panel with a path-prefixed
// multi-tenant WorkspaceTenantProvider so each workspace isolates orders & customers.
func NewMultiTenantAdminPanel(
	orders data.Repository[Order],
	lineItems data.Repository[LineItem],
	customers data.Repository[Customer],
	tenants filago.TenantProvider,
) *filago.Panel {
	return NewAdminPanel(orders, lineItems, customers).Tenant(tenants)
}
