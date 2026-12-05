package widget_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

func TestConcurrentWidgetEvaluationAndAuthorization(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	stats := widget.NewStatsOverview("revenue_stats", func(_ context.Context, filters map[string]any) ([]wire.StatItem, error) {
		calls.Add(1)
		rangeVal, _ := filters["range"].(string)
		return []wire.StatItem{
			widget.Stat("Revenue ("+rangeVal+")", "£18,420.00"),
		}, nil
	}).WithSort(2).WithLiveEvents("filago.resource.changed")

	chart := widget.NewChart("orders_chart", "Orders Over Time", func(_ context.Context, _ map[string]any) (wire.ChartPayload, error) {
		calls.Add(1)
		return wire.ChartPayload{
			Type:   "line",
			Labels: []string{"Mon", "Tue"},
			Datasets: []wire.ChartDataset{
				{Label: "Orders", Data: []float64{12, 19}},
			},
		}, nil
	}).WithSort(1)

	hidden := widget.NewCustom("secret_widget", "SecretPanel", func(_ context.Context, _ map[string]any) (any, error) {
		calls.Add(1)
		return "secret", nil
	}).WithCanView(func(context.Context) bool { return false })

	type miniRow struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	tblRepo := data.NewMemoryRepository(data.MemoryConfig[miniRow]{KeyOf: func(r miniRow) string { return r.ID }}, miniRow{ID: "1", Name: "Alpha"})
	tblBP := table.NewBuilder[miniRow]("latest_items").Columns(table.TextColumn("name")).Build()
	tblWidget := widget.NewTableWidget("latest_items", "Latest Items", tblBP, tblRepo).WithSort(3)

	payloads, err := widget.EvaluateAll(context.Background(), []widget.Widget{stats, chart, hidden, tblWidget}, map[string]any{"range": "7d"})
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(payloads) != 3 {
		t.Fatalf("expected 3 authorized widgets, got %d", len(payloads))
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 fetch calls (hidden excluded), got %d", calls.Load())
	}
	if payloads[0].ID != "orders_chart" || payloads[1].ID != "revenue_stats" || payloads[2].ID != "latest_items" {
		t.Fatalf("unexpected sort order: %+v", payloads)
	}

	// BuildInertiaProps separates deferred widgets cleanly.
	stats.WithDefer(true)
	props, err := widget.BuildInertiaProps(context.Background(), []widget.Widget{stats, chart}, map[string]any{"range": "30d"})
	if err != nil {
		t.Fatalf("BuildInertiaProps: %v", err)
	}
	if _, hasDeferred := props["widget_revenue_stats"]; !hasDeferred {
		t.Fatalf("expected deferred widget prop widget_revenue_stats")
	}
	immediate := props["widgets"].([]wire.WidgetPayload)
	if len(immediate) != 1 || immediate[0].ID != "orders_chart" {
		t.Fatalf("expected 1 immediate widget orders_chart, got %+v", immediate)
	}
}
