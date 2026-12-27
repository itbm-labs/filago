package filago_test

import (
	"errors"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

type stockItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int8   `json:"quantity"`
	Secret   string `json:"secret"`
}

type stockResource struct {
	filago.BaseResource[stockItem]
	repo data.Repository[stockItem]
}

func (r *stockResource) Slug() string                           { return "stock" }
func (r *stockResource) Repository() data.Repository[stockItem] { return r.repo }
func (r *stockResource) Form(b *schema.Builder[stockItem]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("id"),
		schema.TextInput("name"),
		schema.TextInput("quantity").Numeric(),
	).Build()
}

func (r *stockResource) Actions() []*action.Action {
	failing := func(name string, err error) *action.Action {
		return action.New(name).AsHeader().RequiresConfirmation(name, "").
			WithRun(func(*schema.EvalContext, map[string]any) (action.Outcome, error) {
				return action.Close(), err
			})
	}
	return []*action.Action{
		failing("internal_failure", errors.New("dial tcp 10.0.0.5: refused")),
		failing("visible_failure", web.Errorf(http.StatusUnprocessableEntity, "The stock is locked.")),
		failing("field_failure", &data.FieldValueError{Path: "quantity", Err: data.ErrNumberOutOfRange}),
	}
}

func newStockClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	repo := data.NewMemoryRepository(data.MemoryConfig[stockItem]{
		KeyOf: func(i stockItem) string { return i.ID },
	}, stockItem{ID: "s1", Name: "Bolt", Quantity: 5, Secret: "supplier-token"})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return parityAdmin{ID: "1", Name: "Admin"}, true }).
		Pages(filago.NewPage("import", "Import").
			WithSchema(schema.NewBlueprint(schema.TextInput("mode"))).
			OnSubmit(func(_ *web.Request, state map[string]any) error {
				if state["mode"] == "visible" {
					return web.Errorf(http.StatusUnprocessableEntity, "The import is already running.")
				}
				return errors.New("pq: password authentication failed")
			})).
		Resources(filago.BindResource(&stockResource{repo: repo}))

	cfg := laraveltest.Config()
	cfg.App.Debug = false
	return laraveltest.New(t, laravel.Options{
		Config:   cfg,
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})
}

func TestStoreAndUpdateReportValuesThatTheModelCannotHold(t *testing.T) {
	client := newStockClient(t)

	for value, message := range map[string]string{
		"300": "The quantity value is out of range.",
		"1.5": "The quantity field must be a whole number.",
	} {
		state := map[string]any{"state": map[string]any{"id": "s2", "name": "Nut", "quantity": value}}
		client.PostJSON("/admin/stock", state).AssertUnprocessable().AssertJSONPath("errors.quantity.0", message)
		client.PutJSON("/admin/stock/s1", state).AssertUnprocessable().AssertJSONPath("errors.quantity.0", message)
	}
}

func TestStoreAndUpdateResponsesLeaveOutTheModel(t *testing.T) {
	client := newStockClient(t)

	client.PostJSON("/admin/stock", map[string]any{"state": map[string]any{"id": "s2", "name": "Nut", "quantity": 1}}).
		AssertCreated().AssertJSONPath("key", "s2").AssertDontSee("secret")
	client.PutJSON("/admin/stock/s1", map[string]any{"state": map[string]any{"name": "Big bolt"}}).
		AssertOK().AssertJSONPath("key", "s1").AssertDontSee("supplier-token")
}

func TestFormBodyWithoutStateIsRejected(t *testing.T) {
	client := newStockClient(t)

	flat := map[string]any{"id": "s2", "name": "Nut", "quantity": 1}
	client.PostJSON("/admin/stock", flat).AssertBadRequest()
	client.PutJSON("/admin/stock/s1", flat).AssertBadRequest()
}

func TestOnlyWebErrorsShowTheirTextToTheUser(t *testing.T) {
	client := newStockClient(t)

	client.PostJSON("/admin/import", map[string]any{"state": map[string]any{"mode": "visible"}}).
		AssertUnprocessable().AssertSee("The import is already running.")
	client.PostJSON("/admin/import", map[string]any{"state": map[string]any{"mode": "internal"}}).
		AssertStatus(http.StatusInternalServerError).AssertDontSee("password authentication")

	index := client.WithHeader("X-Inertia", "true").Get("/admin/stock")
	index.AssertOK()
	token := index.Prop[string]("table.context_token")
	submit := func(name string) *webtest.Response {
		stack := []wire.MountFrame{{Action: name}}
		mounted := client.PostJSON("/admin/_action/mount", wire.ActionMountRequest{
			WireVersion: wire.Version, ContextToken: token, MountStack: stack,
		})
		mounted.AssertOK()
		return client.PostJSON("/admin/_action/submit", wire.ActionSubmitRequest{
			WireVersion: wire.Version, ActionToken: mounted.JSON[wire.ActionMountResponse]().ActionToken, MountStack: stack,
		})
	}

	submit("internal_failure").AssertStatus(http.StatusInternalServerError).AssertDontSee("10.0.0.5")
	submit("visible_failure").AssertUnprocessable().AssertSee("The stock is locked.")
	submit("field_failure").AssertUnprocessable().
		AssertJSONPath("outcome.type", "halt").
		AssertJSONPath("errors.quantity.0", "The quantity value is out of range.")
}
