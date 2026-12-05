package filagotest_test

import (
	"context"
	"testing"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type product struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

type productResource struct {
	filago.BaseResource[product]
	repo data.Repository[product]
}

func (r *productResource) Slug() string                         { return "products" }
func (r *productResource) Repository() data.Repository[product] { return r.repo }
func (r *productResource) Form(b *schema.Builder[product]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("name").Required(),
		schema.TextInput("price").Numeric().Required(),
	).Build()
}
func (r *productResource) Table(b *table.Builder[product]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("name").Sortable().Searchable(),
		table.TextColumn("price").Money("$", 100),
	).Build()
}

type mockAdmin struct{}

func (mockAdmin) FilagoID() string                            { return "admin_1" }
func (mockAdmin) FilagoName() string                          { return "Admin" }
func (mockAdmin) FilagoAvatarURL() *string                    { return nil }
func (mockAdmin) CanAccessPanel(context.Context, string) bool { return true }

func TestFilagoTestDSLWorkflow(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[product]{
		KeyOf: func(p product) string { return p.ID },
	}, product{ID: "p1", Name: "Widget Pro", Price: 1999})

	panel := filago.NewPanel("admin").
		Resources(filago.BindResource(&productResource{repo: repo}))

	ft := filagotest.New(t, panel)

	// Guest denied.
	ft.VisitResource("products").AssertUnauthorized()

	// Authenticated admin CRUD via DSL.
	ft.ActingAs(mockAdmin{})
	idx := ft.VisitResource("products")
	filagotest.AssertTableTotal(t, idx, 1)

	// Validation error asserted via DSL.
	bad := ft.StoreResource("products", map[string]any{"name": "", "price": 500})
	filagotest.AssertValidationError(t, bad, "name")

	// Valid store creates record.
	ft.StoreResource("products", map[string]any{"name": "Gadget Plus", "price": 4999}).AssertCreated()
	filagotest.AssertTableTotal(t, ft.VisitResource("products"), 2)

	// Delete action via lazy mount + submit.
	tok := filagotest.TableToken(t, idx)
	mounted := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tok,
		MountStack:   []wire.MountFrame{{Action: "delete", RecordKey: "p1"}},
	})
	mounted.AssertOK()
	mountBody := mounted.JSON[wire.ActionMountResponse]()

	submitted := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mountBody.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "delete", RecordKey: "p1"}},
	})
	out := filagotest.AssertActionOutcome(t, submitted, "close")
	filagotest.AssertNotificationTitle(t, out, "Record deleted")
	filagotest.AssertTableTotal(t, ft.VisitResource("products"), 1)
}

func TestFlashNotificationsAreExposedInSharedProps(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[product]{
		KeyOf: func(p product) string { return p.ID },
	})
	panel := filago.NewPanel("admin").
		Resources(filago.BindResource(&productResource{repo: repo}))

	ft := filagotest.New(t, panel).ActingAs(mockAdmin{})
	ft.StoreResource("products", map[string]any{"name": "Gadget", "price": 4999}).AssertCreated()

	idx := ft.VisitResource("products")
	idx.AssertOK()
	flashes := idx.Prop[[]wire.Notification]("filago.flash_notifications")
	if len(flashes) != 1 || flashes[0].Title != "Created successfully" {
		t.Fatalf("expected shared flash notification, got %+v", flashes)
	}
}
