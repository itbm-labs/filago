package filago_test

import (
	"fmt"
	"testing"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type optionOrder struct {
	ID         string           `json:"id"`
	CustomerID string           `json:"customer_id"`
	Kind       string           `json:"kind"`
	Lines      []map[string]any `json:"lines"`
}

type optionOrderResource struct {
	filago.BaseResource[optionOrder]
	repo data.Repository[optionOrder]
}

func (r *optionOrderResource) Slug() string                             { return "orders" }
func (r *optionOrderResource) Repository() data.Repository[optionOrder] { return r.repo }

func (r *optionOrderResource) Form(b *schema.Builder[optionOrder]) *schema.Blueprint {
	isCompany := func(ec *schema.EvalContext) bool { return ec.Get("kind") == "company" }
	return b.Components(
		schema.TextInput("kind"),
		schema.Section("Customer",
			schema.Select("customer_id").Relationship("customers", "name").Searchable(),
		).VisibleFn(isCompany),
		schema.Repeater("lines", schema.Select("customer_id").Relationship("customers", "name").Searchable()),
	).Build()
}

func (r *optionOrderResource) Table(b *table.Builder[optionOrder]) *table.Blueprint {
	return b.Columns(table.TextColumn("id")).Filters(
		table.FormFilter("customer", schema.NewBlueprint(
			schema.Select("id").Relationship("customers", "name").Preload().OptionsLimit(5),
		), func(state map[string]any) ([]data.FilterClause, []wire.FilterIndicator) {
			return []data.FilterClause{{Key: "customer_id", Operator: "eq", Value: state["id"]}}, nil
		}),
	).Build()
}

func newOptionPanel(t *testing.T) *filagotest.Harness {
	t.Helper()
	customers := make([]secCustomer, 1500)
	for i := range customers {
		customers[i] = secCustomer{ID: fmt.Sprintf("c%04d", i), Name: fmt.Sprintf("Customer %04d", i)}
	}
	panel := filago.NewPanel("admin").Resources(
		filago.BindResource(&secCustomerResource{repo: data.NewMemoryRepository(data.MemoryConfig[secCustomer]{
			KeyOf: func(c secCustomer) string { return c.ID },
		}, customers...)}),
		filago.BindResource(&optionOrderResource{repo: data.NewMemoryRepository(data.MemoryConfig[optionOrder]{
			KeyOf: func(o optionOrder) string { return o.ID },
		},
			optionOrder{ID: "o1", CustomerID: "c1400", Kind: "company"},
			optionOrder{ID: "o2", CustomerID: "deleted", Kind: "company"},
		)}),
	)
	return filagotest.New(t, panel).ActingAs(secUser{id: "u1", name: "Admin"})
}

func nodeOptions(t *testing.T, node wire.SchemaNode) []string {
	t.Helper()
	raw, _ := node.Props["options"].([]any)
	labels := make([]string, 0, len(raw))
	for _, opt := range raw {
		labels = append(labels, opt.(map[string]any)["label"].(string))
	}
	return labels
}

func TestRelationshipSelectAcceptsAnyVisibleRecord(t *testing.T) {
	ft := newOptionPanel(t)
	order := func(customer string) map[string]any {
		return map[string]any{"id": "o1", "kind": "company", "customer_id": customer}
	}

	filagotest.AssertFormHasNoErrors(t, ft.UpdateResource("orders", "o1", order("c1499")))
	filagotest.AssertValidationError(t, ft.UpdateResource("orders", "o1", order("nobody")), "customer_id")

	// A record keeps the related record that it already has, but another record cannot use it.
	filagotest.AssertFormHasNoErrors(t, ft.UpdateResource("orders", "o2", order("deleted")))
	filagotest.AssertValidationError(t, ft.UpdateResource("orders", "o1", order("deleted")), "customer_id")
}

func TestRelationshipSelectShowsTheLabelOfTheSelectedRecord(t *testing.T) {
	ft := newOptionPanel(t)
	form := ft.VisitEdit("orders", "o1").AssertOK().Prop[wire.SchemaPayload]("schema")

	if got := nodeOptions(t, form.Nodes[1].Children[0]); len(got) != 1 || got[0] != "Customer 1400" {
		t.Fatalf("options of the selected record = %v", got)
	}
}

func TestOptionSearchUsesTheCurrentFormState(t *testing.T) {
	ft := newOptionPanel(t)
	token := filagotest.SchemaToken(t, ft.VisitCreate("orders"))
	search := func(path string, state map[string]any) wire.SchemaOptionsRequest {
		return wire.SchemaOptionsRequest{ContextToken: token, Path: path, Search: "1234", State: state}
	}

	ft.SearchOptions(search("customer_id", map[string]any{"kind": "person"})).AssertNotFound()
	ft.SearchOptions(search("customer_id", map[string]any{"kind": "company"})).
		AssertOK().AssertJSONPath("options.0.value", "c1234")
	ft.SearchOptions(search("lines.new.customer_id", map[string]any{
		"lines": map[string]any{"new": map[string]any{}},
	})).AssertOK().AssertJSONPath("options.0.value", "c1234")
}

func TestTableFilterLoadsRelationshipOptions(t *testing.T) {
	ft := newOptionPanel(t)
	index := ft.FilterTable("orders", map[string]any{"customer": map[string]any{"id": "c1400"}}).AssertOK()
	filter := index.Prop[wire.TablePayload]("table").FiltersSchema.Nodes[0]

	// The first five options, and the selected one.
	got := nodeOptions(t, filter.Children[0])
	if len(got) != 6 || got[5] != "Customer 1400" {
		t.Fatalf("filter options = %v", got)
	}

	token := filagotest.TableToken(t, index)
	ft.SearchOptions(wire.SchemaOptionsRequest{ContextToken: token, Path: "customer.id", Search: "1234"}).
		AssertOK().AssertJSONPath("options.0.value", "c1234")
	ft.SearchOptions(wire.SchemaOptionsRequest{ContextToken: token, Path: "customer.other"}).AssertForbidden()
}
