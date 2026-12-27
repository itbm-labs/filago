package widget_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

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
	tblWidget := widget.NewTableWidget("latest_items", "Latest Items", tblBP, tblRepo).WithSort(3).WithPollInterval("15s")
	customWidget := widget.NewCustom("activity_feed", "ActivityFeed", func(_ context.Context, _ map[string]any) (any, error) {
		return map[string]any{"items": 4}, nil
	}).WithSort(4).WithPollInterval("60s")

	payloads, err := widget.EvaluateAll(context.Background(), []widget.Widget{stats, chart, hidden, tblWidget, customWidget}, map[string]any{"range": "7d"})
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(payloads) != 4 {
		t.Fatalf("expected 4 authorized widgets, got %d", len(payloads))
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 fetch calls (hidden excluded), got %d", calls.Load())
	}
	if payloads[0].ID != "orders_chart" || payloads[1].ID != "revenue_stats" || payloads[2].ID != "latest_items" || payloads[3].ID != "activity_feed" {
		t.Fatalf("unexpected sort order: %+v", payloads)
	}
	if payloads[2].PollInterval != "15s" {
		t.Fatalf("expected TableWidget PollInterval=15s, got %q", payloads[2].PollInterval)
	}
	if payloads[3].PollInterval != "60s" {
		t.Fatalf("expected CustomWidget PollInterval=60s, got %q", payloads[3].PollInterval)
	}

	// BuildInertiaProps separates deferred widgets cleanly.
	stats.WithDefer(true)
	props := widget.BuildInertiaProps(context.Background(), []widget.Widget{stats, chart}, map[string]any{"range": "30d"}, "")
	if _, hasDeferred := props["widget_revenue_stats"]; !hasDeferred {
		t.Fatalf("expected deferred widget prop widget_revenue_stats")
	}
	if _, separate := props["widget_orders_chart"]; separate {
		t.Fatalf("a widget that is not deferred must be in the widgets prop only")
	}
}

func TestDeferredWidgetRescueAndLivePropsInertiaIntegration(t *testing.T) {
	liveStats := widget.NewStatsOverview("live_stats", func(_ context.Context, _ map[string]any) ([]wire.StatItem, error) {
		return []wire.StatItem{widget.Stat("Active", "42")}, nil
	}).WithSort(1).WithLiveEvents("filago.resource.changed")

	failingDeferred := widget.NewChart("broken_chart", "Broken Chart", func(_ context.Context, _ map[string]any) (wire.ChartPayload, error) {
		return wire.ChartPayload{}, errors.New("upstream analytics timeout")
	}).WithSort(2).WithDefer(true).WithLiveEvents("filago.orders.updated", "filago.resource.changed")

	widgets := []widget.Widget{liveStats, failingDeferred}
	const panelChannel = "filago.admin.tenant.acme.broadcast"

	client := laraveltest.New(t, laravel.Options{
		Config: laraveltest.Config(),
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
		Routes: laravel.Routes{
			Web: func(r *routing.Router, _ *config.Config) {
				r.Get("/dashboard", func(req *web.Request) *web.Response {
					props := widget.BuildInertiaProps(req.Context(), widgets, map[string]any{}, panelChannel)
					return inertia.Render("Filago/Dashboard", props)
				})
			},
		},
	})

	type inertiaPage struct {
		Component     string              `json:"component"`
		Props         map[string]any      `json:"props"`
		DeferredProps map[string][]string `json:"deferredProps"`
		LiveProps     map[string]struct {
			Listeners []struct {
				Channel struct {
					Name string `json:"name"`
					Type string `json:"type"`
				} `json:"channel"`
				Events []string `json:"events"`
			} `json:"listeners"`
		} `json:"liveProps"`
	}

	// 1. Initial Inertia visit includes immediate live widget, defers broken_chart, and wires LiveOn for both.
	initial := client.WithHeader("X-Inertia", "true").Get("/dashboard")
	initial.AssertOK()

	var page inertiaPage
	if err := json.Unmarshal([]byte(initial.Body), &page); err != nil {
		t.Fatalf("unmarshal initial Inertia page: %v body=%s", err, initial.Body)
	}
	if len(page.DeferredProps["widgets"]) != 1 || page.DeferredProps["widgets"][0] != "widget_broken_chart" {
		t.Fatalf("expected widget_broken_chart deferred, got %+v", page.DeferredProps)
	}

	widgetsLive, ok := page.LiveProps["widgets"]
	if !ok || len(widgetsLive.Listeners) != 1 {
		t.Fatalf("expected liveProps.widgets listener, got %+v", page.LiveProps)
	}
	if widgetsLive.Listeners[0].Channel.Name != panelChannel || widgetsLive.Listeners[0].Channel.Type != "private" {
		t.Fatalf("unexpected liveProps.widgets channel: %+v", widgetsLive.Listeners[0].Channel)
	}
	if len(widgetsLive.Listeners[0].Events) != 1 || widgetsLive.Listeners[0].Events[0] != "filago.resource.changed" {
		t.Fatalf("unexpected liveProps.widgets events: %+v", widgetsLive.Listeners[0].Events)
	}

	deferredLive, ok := page.LiveProps["widget_broken_chart"]
	if !ok || len(deferredLive.Listeners) != 1 || len(deferredLive.Listeners[0].Events) != 2 {
		t.Fatalf("expected liveProps.widget_broken_chart with 2 events, got %+v", page.LiveProps)
	}

	// 2. The failing deferred widget says that it failed, and its error goes to the log.
	partial := client.
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Partial-Component", "Filago/Dashboard").
		WithHeader("X-Inertia-Partial-Data", "widget_broken_chart").
		Get("/dashboard")
	partial.AssertOK().AssertProp("widget_broken_chart.failed", true).AssertPropMissing("widget_broken_chart.data")
}

func TestEvaluateAllKeepsTheWidgetsThatWork(t *testing.T) {
	t.Parallel()

	payloads, err := widget.EvaluateAll(t.Context(), []widget.Widget{
		widget.NewCustom("broken", "Broken", func(context.Context, map[string]any) (any, error) {
			return "partial", errors.New("timeout")
		}),
		widget.NewCustom("works", "Works", func(context.Context, map[string]any) (any, error) { return "ok", nil }),
	}, nil)
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(payloads) != 2 || !payloads[0].Failed || payloads[0].Data != nil || payloads[1].Failed || payloads[1].Data != "ok" {
		t.Fatalf("expected one failed and one loaded widget, got %+v", payloads)
	}
}
