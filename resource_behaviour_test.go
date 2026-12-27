package filago_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type note struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
	Locked   bool   `json:"locked"`
}

// noteResource is a resource whose parts each test can replace.
type noteResource struct {
	filago.BaseResource[note]
	repo    data.Repository[note]
	form    *schema.Blueprint
	actions []*action.Action
	policy  filago.ResourcePolicy[note]
	modal   bool
}

func (r *noteResource) Slug() string                      { return "notes" }
func (r *noteResource) Repository() data.Repository[note] { return r.repo }
func (r *noteResource) SimpleModalMode() bool             { return r.modal }
func (r *noteResource) Actions() []*action.Action         { return r.actions }
func (r *noteResource) Policy() filago.ResourcePolicy[note] {
	if r.policy == nil {
		return nil
	}
	return r.policy
}
func (r *noteResource) Form(*schema.Builder[note]) *schema.Blueprint { return r.form }
func (r *noteResource) Table(b *table.Builder[note]) *table.Blueprint {
	return b.Columns(table.TextColumn("title").Sortable()).Reorderable("position").Build()
}

func newNotes(t *testing.T, res *noteResource, notes ...note) *filagotest.Harness {
	t.Helper()
	res.repo = data.NewMemoryRepository(data.MemoryConfig[note]{
		KeyOf:  func(n note) string { return n.ID },
		SetKey: func(n *note, key string) { n.ID = key },
	}, notes...)
	return filagotest.New(t, filago.NewPanel("admin").Resources(filago.BindResource(res))).ActingAs(nestedUser{})
}

func (r *noteResource) find(t *testing.T, key string) note {
	t.Helper()
	n, err := r.repo.Find(t.Context(), key, "")
	if err != nil {
		t.Fatalf("find %s: %v", key, err)
	}
	return n
}

func titleForm() *schema.Blueprint {
	return schema.NewBlueprint(schema.TextInput("title").Required())
}

func TestAResourceWithoutAFormSavesNoClientValues(t *testing.T) {
	res := &noteResource{}
	h := newNotes(t, res)
	h.StoreResource("notes", map[string]any{"title": "from the client", "locked": true}).AssertCreated()
	page, err := res.repo.Paginate(t.Context(), data.QuerySpec{Page: 1, PerPage: 10}, nil)
	if err != nil || len(page.Items) != 1 || page.Items[0].Title != "" || page.Items[0].Locked {
		t.Fatalf("saved notes = %+v, %v", page.Items, err)
	}
}

func TestRecordKeysCanHaveAnyCharacter(t *testing.T) {
	const key = "2026/03 é?"
	res := &noteResource{form: titleForm()}
	h := newNotes(t, res, note{ID: key, Title: "old"})
	h.VisitEdit("notes", key).AssertOK().AssertProp("schema.state.title", "old")
	h.UpdateResource("notes", key, map[string]any{"title": "new"}).AssertOK()
	if got := res.find(t, key).Title; got != "new" {
		t.Errorf("title = %q", got)
	}
	filagotest.AssertCanSeeTableRecords(t, h.VisitResource("notes"), key)
}

// lockedPolicy denies the deletion of locked notes, and the reorder of the table.
type lockedPolicy struct{ filago.AllowAllPolicy[note] }

func (lockedPolicy) Delete(_ context.Context, _ filago.PanelUser, n note) bool { return !n.Locked }
func (lockedPolicy) Reorder(context.Context, filago.PanelUser) bool            { return false }

func TestABulkActionWithADeniedRecordChangesNothing(t *testing.T) {
	res := &noteResource{policy: lockedPolicy{}}
	h := newNotes(t, res, note{ID: "1"}, note{ID: "2", Locked: true})
	h.CallBulkAction("notes", "bulk_delete", []string{"1", "2"}, nil).AssertForbidden()
	res.find(t, "1")

	h.CallBulkAction("notes", "bulk_delete", nil, nil).AssertUnprocessable()
	h.CallBulkAction("notes", "bulk_delete", []string{"1"}, nil).AssertOK()
	if _, err := res.repo.Find(t.Context(), "1", ""); !errors.Is(err, data.ErrNotFound) {
		t.Errorf("error for the deleted note = %v", err)
	}
}

func TestTheTableAllowsReorderOnlyWhenItWorks(t *testing.T) {
	notes := []note{{ID: "a", Title: "2", Position: 1}, {ID: "b", Title: "1", Position: 2}}
	reorder := func(h *filagotest.Harness) bool {
		return h.VisitResource("notes").AssertOK().Prop[wire.TablePayload]("table").Reorderable.Enabled
	}
	h := newNotes(t, &noteResource{}, notes...)
	if !reorder(h) {
		t.Error("the user can reorder the table in the order of its positions")
	}
	if h.SortTable("notes", "title", "asc").Prop[wire.TablePayload]("table").Reorderable.Enabled {
		t.Error("a table in another order must not offer the reorder")
	}
	if reorder(newNotes(t, &noteResource{policy: lockedPolicy{}}, notes...)) {
		t.Error("the policy denies the reorder")
	}
}

func TestTheViewModalIsReadOnly(t *testing.T) {
	h := newNotes(t, &noteResource{modal: true, form: titleForm()}, note{ID: "1", Title: "Plan"})
	token := filagotest.TableToken(t, h.VisitResource("notes"))
	stack := []wire.MountFrame{{Action: "view", RecordKey: "1"}}
	mounted := h.MountAction(wire.ActionMountRequest{ContextToken: token, MountStack: stack}).AssertOK().JSON[wire.ActionMountResponse]()
	if mounted.Modal.SubmitLabel != "" || mounted.Schema == nil || !mounted.Schema.Nodes[0].Disabled {
		t.Fatalf("view modal = %+v", mounted)
	}
}

// The values that FillForm returns can decide what the form shows. The client cannot replace
// them, because they are not values of a field.
func TestSubmitUsesTheValuesOfFillForm(t *testing.T) {
	var got map[string]any
	act := action.New("close").AsRow().
		WithSchema(schema.NewBlueprint(schema.TextInput("reason").Required().VisibleFn(func(ec *schema.EvalContext) bool {
			return ec.Get("needs_reason") == true
		}))).
		WithFillForm(func(*schema.EvalContext) (map[string]any, error) {
			return map[string]any{"needs_reason": true}, nil
		}).
		WithRun(func(_ *schema.EvalContext, data map[string]any) (action.Outcome, error) {
			got = data
			return action.Close(), nil
		})
	h := newNotes(t, &noteResource{actions: []*action.Action{act}}, note{ID: "1"})
	filagotest.AssertValidationError(t, h.CallTableAction("notes", "close", "1", map[string]any{"needs_reason": false}), "reason")
	h.CallTableAction("notes", "close", "1", map[string]any{"reason": "Duplicate"}).AssertOK()
	if len(got) != 1 || got["reason"] != "Duplicate" {
		t.Errorf("form data = %v", got)
	}
}

func TestLiveFieldsOfAPageUseItsInitialState(t *testing.T) {
	page := filago.NewPage("settings", "Settings").
		WithSchema(schema.NewBlueprint(
			schema.TextInput("name").Live(),
			schema.TextInput("tax_id").VisibleFn(func(ec *schema.EvalContext) bool { return ec.Get("country") == "GB" }),
		)).
		InitialState(func(*web.Request) (map[string]any, error) {
			return map[string]any{"country": "GB", "name": "Acme"}, nil
		})
	h := filagotest.New(t, filago.NewPanel("admin").Pages(page)).ActingAs(nestedUser{})
	form := h.Visit("settings").AssertOK()
	form.AssertProp("schema.nodes.1.visible", true).AssertPropMissing("schema.state.country")
	changed := h.EvaluateSchema(wire.SchemaEvalRequest{
		ContextToken: filagotest.SchemaToken(t, form),
		TriggerPath:  "name",
		State:        map[string]any{"name": "Globex"},
		PrevState:    map[string]any{"name": "Acme"},
	}).AssertOK().JSON[wire.SchemaEvalResponse]()
	for id, patch := range changed.NodePatches {
		if patch.Visible != nil && !*patch.Visible {
			t.Errorf("the change hides the field %s", id)
		}
	}
}

func TestStrictAuthorizationDeniesUndefinedAbilities(t *testing.T) {
	for _, strict := range []bool{false, true} {
		res := &noteResource{policy: filago.AbilityPolicy[nestedUser, note]{}}
		res.repo = data.NewMemoryRepository(data.MemoryConfig[note]{KeyOf: func(n note) string { return n.ID }})
		panel := filago.NewPanel("admin").StrictAuthorization(strict).Resources(filago.BindResource(res))
		want := http.StatusOK
		if strict {
			want = http.StatusForbidden
		}
		if got := filagotest.New(t, panel).ActingAs(nestedUser{}).VisitResource("notes").Status; got != want {
			t.Errorf("strict %v: status = %d, want %d", strict, got, want)
		}
	}
}

func TestBootRejectsURLsThatConflict(t *testing.T) {
	resource := func() filago.RegisteredResource {
		return filago.BindResource(&noteResource{repo: data.NewMemoryRepository(data.MemoryConfig[note]{KeyOf: func(n note) string { return n.ID }})})
	}
	if err := filago.NewPanel("admin").Resources(resource()).Pages(filago.NewPage("notes", "Notes")).Boot(); !errors.Is(err, filago.ErrDuplicateSlug) {
		t.Errorf("page and resource with one URL: %v", err)
	}
	orphan := filago.BindResource(&nestedProjectResource{repo: data.NewMemoryRepository(data.MemoryConfig[nestedProject]{KeyOf: func(p nestedProject) string { return p.ID }})})
	if err := filago.NewPanel("admin").Resources(orphan).Boot(); err == nil {
		t.Error("expected an error for a nested resource without its parent")
	}
}

func TestRowActionsHaveTheOrderOfTheResource(t *testing.T) {
	reg := action.NewRegistry(action.New("view"), action.New("edit"))
	custom := action.New("edit").WithLabel("Change")
	reg.Add(action.New("approve"), custom)
	reg.AddMissing(action.New("edit"), action.New("delete"))
	var names []string
	for _, act := range reg.List() {
		names = append(names, act.Name)
	}
	if want := []string{"view", "edit", "approve", "delete"}; !slices.Equal(names, want) {
		t.Fatalf("got %v, want %v", names, want)
	}
	if got, _ := reg.Resolve([]wire.MountFrame{{Action: "edit"}}); got != custom {
		t.Fatal("the action of the resource must replace the built-in one")
	}
}
