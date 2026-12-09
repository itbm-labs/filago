package filagotest_test

import (
	"context"
	"testing"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type dslUser struct{}

func (dslUser) FilagoID() string                            { return "u1" }
func (dslUser) FilagoName() string                          { return "Tester" }
func (dslUser) FilagoAvatarURL() *string                    { return nil }
func (dslUser) CanAccessPanel(context.Context, string) bool { return true }

type dslItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Secret string `json:"secret"`
}

type dslItemResource struct {
	filago.BaseResource[dslItem]
	repo data.Repository[dslItem]
}

func (r *dslItemResource) Slug() string                         { return "items" }
func (r *dslItemResource) Repository() data.Repository[dslItem] { return r.repo }
func (r *dslItemResource) Form(b *schema.Builder[dslItem]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("name").Required(),
		schema.Select("status").Options(
			wire.SelectOption{Value: "draft", Label: "Draft"},
			wire.SelectOption{Value: "live", Label: "Live"},
		).Required(),
	).Build()
}
func (r *dslItemResource) Table(b *table.Builder[dslItem]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("name").Sortable().Searchable(),
		table.TextColumn("status").Sortable(),
		table.TextColumn("secret").HiddenByDefault(),
	).Filters(
		table.SelectFilter("status",
			wire.SelectOption{Value: "draft", Label: "Draft"},
			wire.SelectOption{Value: "live", Label: "Live"},
		),
	).Build()
}
func (r *dslItemResource) Actions() []*action.Action {
	return []*action.Action{
		action.New("publish").AsRow().WithRun(func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
			rec, err := r.repo.Find(ec.Ctx, ec.RecordKey, ec.TenantID)
			if err != nil {
				return action.Halt(), err
			}
			rec.Status = "live"
			if err := r.repo.Update(ec.Ctx, &rec); err != nil {
				return action.Halt(), err
			}
			return action.Close().WithNotification(notify.Success("Published").Build()), nil
		}),
		action.New("bulk_publish").AsBulk().ChunkSelectedRecords(50, func(ec *schema.EvalContext, keys []string, _ map[string]any) error {
			for _, k := range keys {
				if rec, err := r.repo.Find(ec.Ctx, k, ec.TenantID); err == nil {
					rec.Status = "live"
					_ = r.repo.Update(ec.Ctx, &rec)
				}
			}
			return nil
		}),
	}
}

func TestFilamentStyleDSL(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[dslItem]{
		KeyOf: func(i dslItem) string { return i.ID },
	},
		dslItem{ID: "i1", Name: "Alpha", Status: "draft", Secret: "s1"},
		dslItem{ID: "i2", Name: "Beta", Status: "live", Secret: "s2"},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&dslItemResource{repo: repo}))

	ft := filagotest.New(t, panel).ActingAs(dslUser{})

	// Table column visibility assertions.
	idx := ft.VisitResource("items")
	filagotest.AssertTableColumnExists(t, idx, "name")
	filagotest.AssertTableColumnVisible(t, idx, "name")
	filagotest.AssertTableColumnHidden(t, idx, "secret")
	filagotest.AssertCanSeeTableRecords(t, idx, "i1", "i2")

	// Search, Filter, Sort helpers.
	searched := ft.SearchTable("items", "Alpha")
	filagotest.AssertCanSeeTableRecords(t, searched, "i1")
	filagotest.AssertCanNotSeeTableRecords(t, searched, "i2")

	filtered := ft.FilterTable("items", map[string]any{"status": "live"})
	filagotest.AssertCanSeeTableRecords(t, filtered, "i2")
	filagotest.AssertCanNotSeeTableRecords(t, filtered, "i1")

	sorted := ft.SortTable("items", "name", "desc")
	sorted.AssertOK()

	// Form helpers & assertions.
	edit := ft.VisitEdit("items", "i1")
	filagotest.AssertFormSet(t, edit, map[string]any{"name": "Alpha", "status": "draft"})

	bad := ft.FillForm("items", map[string]any{"name": ""})
	filagotest.AssertFormHasErrors(t, bad, "name", "status")

	good := ft.FillEditForm("items", "i1", map[string]any{"name": "Alpha Renamed", "status": "draft"})
	filagotest.AssertFormHasNoErrors(t, good)

	// Row & Bulk action DSL helpers.
	rowRes := ft.CallTableAction("items", "publish", "i1", nil)
	out := filagotest.AssertActionOutcome(t, rowRes, "close")
	filagotest.AssertNotificationTitle(t, out, "Published")

	bulkRes := ft.CallBulkAction("items", "bulk_publish", []string{"i1", "i2"}, nil)
	filagotest.AssertActionOutcome(t, bulkRes, "close")
}
