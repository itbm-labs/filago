package commerce_test

import (
	"context"
	"testing"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/examples/commerce"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/wire"
)

type demoAdmin struct{}

func (demoAdmin) FilagoID() string                            { return "usr_admin" }
func (demoAdmin) FilagoName() string                          { return "Alex Rivera" }
func (demoAdmin) FilagoAvatarURL() *string                    { return nil }
func (demoAdmin) CanAccessPanel(context.Context, string) bool { return true }

func TestCommerceExampleEndToEnd(t *testing.T) {
	orders := data.NewMemoryRepository(data.MemoryConfig[commerce.Order]{
		KeyOf: func(o commerce.Order) string { return o.ID },
		TabPredicates: map[string]func(commerce.Order) bool{
			"unpaid": func(o commerce.Order) bool { return o.Status == commerce.StatusPending },
			"paid":   func(o commerce.Order) bool { return o.Status == commerce.StatusPaid },
		},
	},
		commerce.Order{ID: "ord_1", Number: "INV-1001", CustomerID: "cust_1", Status: commerce.StatusPending, TotalCents: 12900},
		commerce.Order{ID: "ord_2", Number: "INV-1002", CustomerID: "cust_1", Status: commerce.StatusPaid, TotalCents: 49900},
	)

	lineItems := data.NewMemoryRepository(data.MemoryConfig[commerce.LineItem]{
		KeyOf: func(i commerce.LineItem) string { return i.ID },
	},
		commerce.LineItem{ID: "li_1", OrderID: "ord_1", SKU: "PRO-PLAN", Quantity: 1, UnitPriceCents: 12900},
	)

	customers := data.NewMemoryRepository(data.MemoryConfig[commerce.Customer]{
		KeyOf: func(c commerce.Customer) string { return c.ID },
	},
		commerce.Customer{ID: "cust_1", Name: "Northwind Ltd", Email: "billing@northwind.test"},
	)

	panel := commerce.NewAdminPanel(orders, lineItems, customers)
	ft := filagotest.New(t, panel).ActingAs(demoAdmin{})

	// 1. Dashboard with live KPI stats widget and plugin render hook.
	dash := ft.Visit("")
	dash.AssertOK().AssertInertia("Filago/Dashboard")
	dash.AssertProp("widgets.0.data.0.value", "2")
	dash.AssertProp("widgets.0.data.1.value", "£628.00")

	// 2. Cluster sub-page renders inside Settings cluster.
	billing := ft.Visit("settings/billing")
	billing.AssertOK().AssertProp("plan", "Enterprise")
	billing.AssertProp("filago.cluster.slug", "settings")

	// 3. Orders ListRecords with tab filtering & summary totals.
	unpaid := ft.Visit("orders?tab=unpaid")
	filagotest.AssertTableTotal(t, unpaid, 1)

	// 4. Order View page renders Infolist + LineItems RelationManager tab.
	view := ft.VisitView("orders", "ord_1")
	view.AssertOK().AssertInertia("Filago/ResourceView")
	view.AssertProp("relation_managers.0.key", "line_items")
	view.AssertProp("relation_managers.0.table.pagination.total", float64(1))

	// 5. Lazy Refund Action transitions ord_1 status to refunded.
	idx := ft.VisitResource("orders")
	tok := filagotest.TableToken(t, idx)
	mounted := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   []wire.MountFrame{{Action: "refund", RecordKey: "ord_1"}},
	})
	mounted.AssertOK()
	m := mounted.JSON[wire.ActionMountResponse]()

	submitted := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: m.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "refund", RecordKey: "ord_1"}},
		State:       map[string]any{"reason": "Duplicate invoice"},
	})
	out := filagotest.AssertActionOutcome(t, submitted, "close")
	filagotest.AssertNotificationTitle(t, out, "Order refunded")

	updated, err := orders.Find(context.Background(), "ord_1", "")
	if err != nil || updated.Status != commerce.StatusRefunded {
		t.Fatalf("expected ord_1 refunded, got %+v err=%v", updated, err)
	}

	// 6. Global search finds INV-1002.
	ft.GlobalSearch("1002").AssertOK().AssertJSONPath("0.title", "INV-1002")
}

func TestCommerceMultiTenantIsolation(t *testing.T) {
	orders := data.NewMemoryRepository(data.MemoryConfig[commerce.Order]{
		KeyOf:    func(o commerce.Order) string { return o.ID },
		TenantOf: func(o commerce.Order) string { return o.TenantID },
	},
		commerce.Order{ID: "ord_a1", TenantID: "ws_acme", Number: "ACME-001", Status: commerce.StatusPaid, TotalCents: 15000},
		commerce.Order{ID: "ord_g1", TenantID: "ws_globex", Number: "GLOB-001", Status: commerce.StatusPending, TotalCents: 25000},
	)
	lineItems := data.NewMemoryRepository(data.MemoryConfig[commerce.LineItem]{
		KeyOf: func(i commerce.LineItem) string { return i.ID },
	})
	customers := data.NewMemoryRepository(data.MemoryConfig[commerce.Customer]{
		KeyOf:    func(c commerce.Customer) string { return c.ID },
		TenantOf: func(c commerce.Customer) string { return c.TenantID },
	})

	tenants := &commerce.WorkspaceTenantProvider{
		Workspaces: map[string]commerce.Workspace{
			"acme":   {ID: "ws_acme", Slug: "acme", Name: "Acme Corp"},
			"globex": {ID: "ws_globex", Slug: "globex", Name: "Globex Inc"},
		},
		Members: map[string][]string{
			"usr_admin": {"ws_acme"},
		},
	}

	panel := commerce.NewMultiTenantAdminPanel(orders, lineItems, customers, tenants)
	ft := filagotest.New(t, panel).ActingAs(demoAdmin{})

	// Allowed workspace only sees Acme's order.
	ft.Tenant("acme")
	acmeOrders := ft.VisitResource("orders")
	filagotest.AssertTableTotal(t, acmeOrders, 1)
	filagotest.AssertCanSeeTableRecords(t, acmeOrders, "ord_a1")
	filagotest.AssertCanNotSeeTableRecords(t, acmeOrders, "ord_g1")

	// Unauthorized workspace is blocked with 403 Forbidden.
	ft.Tenant("globex")
	ft.VisitResource("orders").AssertForbidden()
}
