// Package widget implements Filago's Dashboard and Resource page widgets
// (StatsOverview, Chart, TableWidget, CustomWidget) with concurrent data fetching
// via go.laravel.com/task and Inertia Defer/Live integration.
package widget

import (
	"context"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

// Widget is the core interface implemented by all Filago dashboard and resource widgets.
type Widget interface {
	ID() string
	Kind() string // "stats_overview" | "chart" | "table" | "custom"
	ColumnSpan() wire.ResponsiveSpan
	Sort() int
	CanView(ctx context.Context) bool
	Defer() bool          // Wraps payload in inertia.Defer(...)
	LiveEvents() []string // Reverb event names for inertia.Live(...)
	PollInterval() string // Optional fallback, e.g., "30s"
	Data(ctx context.Context, filters map[string]any) (any, error)
}

// HasHeading is optionally implemented by widgets with a visible card heading.
type HasHeading interface {
	Heading() string
}

// HasComponent is optionally implemented by custom widgets referencing a frontend registry component.
type HasComponent interface {
	Component() string
}

// HasFiltersForm is implemented by dashboards that expose shared filter controls to widgets.
type HasFiltersForm interface {
	FiltersSchema() *schema.Blueprint
}

// Base has the settings of all widget types. W is the type of the widget, which the With
// methods return.
type Base[W any] struct {
	widget       W
	id           string
	kind         string
	heading      string
	component    string
	columnSpan   wire.ResponsiveSpan
	sort         int
	canViewFn    func(ctx context.Context) bool
	deferLoad    bool
	liveEvents   []string
	pollInterval string
}

func newBase[W any](widget W, id, kind string) Base[W] {
	return Base[W]{
		widget:     widget,
		id:         id,
		kind:       kind,
		columnSpan: wire.ResponsiveSpan{Default: 12},
	}
}

func (b *Base[W]) ID() string                      { return b.id }
func (b *Base[W]) Kind() string                    { return b.kind }
func (b *Base[W]) Heading() string                 { return b.heading }
func (b *Base[W]) Component() string               { return b.component }
func (b *Base[W]) ColumnSpan() wire.ResponsiveSpan { return b.columnSpan }
func (b *Base[W]) Sort() int                       { return b.sort }
func (b *Base[W]) Defer() bool                     { return b.deferLoad }
func (b *Base[W]) LiveEvents() []string            { return b.liveEvents }
func (b *Base[W]) PollInterval() string            { return b.pollInterval }

// CanView reports whether the user can see the widget.
func (b *Base[W]) CanView(ctx context.Context) bool {
	return b.canViewFn == nil || b.canViewFn(ctx)
}

// WithHeading sets the title of the card.
func (b *Base[W]) WithHeading(heading string) W {
	b.heading = heading
	return b.widget
}

// WithSort sets the position of the widget. The widget with the lowest number is first.
func (b *Base[W]) WithSort(position int) W {
	b.sort = position
	return b.widget
}

// WithColumnSpan sets the width of the widget in a grid of 12 columns.
func (b *Base[W]) WithColumnSpan(span wire.ResponsiveSpan) W {
	b.columnSpan = span
	return b.widget
}

// WithCanView hides the widget from the users that fn returns false for.
func (b *Base[W]) WithCanView(fn func(context.Context) bool) W {
	b.canViewFn = fn
	return b.widget
}

// WithDefer loads the data of the widget after the page.
func (b *Base[W]) WithDefer(enabled ...bool) W {
	b.deferLoad = optional.Bool(enabled)
	return b.widget
}

// WithLiveEvents loads the widget again when one of the events is broadcast.
func (b *Base[W]) WithLiveEvents(events ...string) W {
	b.liveEvents = append(b.liveEvents, events...)
	return b.widget
}

// WithPollInterval loads the widget again after each interval, for example "30s".
func (b *Base[W]) WithPollInterval(interval string) W {
	b.pollInterval = interval
	return b.widget
}

// Stat builds one KPI card for StatsOverviewWidget.
func Stat(label, value string) wire.StatItem {
	return wire.StatItem{Label: label, Value: value}
}

// StatsOverviewWidget renders a responsive grid of KPI stat cards.
type StatsOverviewWidget struct {
	Base[*StatsOverviewWidget]
	fetch func(ctx context.Context, filters map[string]any) ([]wire.StatItem, error)
}

// NewStatsOverview creates a StatsOverviewWidget.
func NewStatsOverview(id string, fetch func(ctx context.Context, filters map[string]any) ([]wire.StatItem, error)) *StatsOverviewWidget {
	w := &StatsOverviewWidget{fetch: fetch}
	w.Base = newBase(w, id, "stats_overview")
	return w
}

func (w *StatsOverviewWidget) Data(ctx context.Context, filters map[string]any) (any, error) {
	if w.fetch == nil {
		return []wire.StatItem{}, nil
	}
	return w.fetch(ctx, filters)
}

// ChartWidget renders a line, bar, area, pie, or doughnut chart.
type ChartWidget struct {
	Base[*ChartWidget]
	fetch func(ctx context.Context, filters map[string]any) (wire.ChartPayload, error)
}

// NewChart creates a ChartWidget.
func NewChart(id, heading string, fetch func(ctx context.Context, filters map[string]any) (wire.ChartPayload, error)) *ChartWidget {
	w := &ChartWidget{fetch: fetch}
	w.Base = newBase(w, id, "chart")
	return w.WithHeading(heading).WithColumnSpan(wire.ResponsiveSpan{Default: 12, LG: 6})
}

func (w *ChartWidget) Data(ctx context.Context, filters map[string]any) (any, error) {
	if w.fetch == nil {
		return wire.ChartPayload{Labels: []string{}, Datasets: []wire.ChartDataset{}}, nil
	}
	payload, err := w.fetch(ctx, filters)
	if err != nil {
		return wire.ChartPayload{}, err
	}
	if payload.Labels == nil {
		payload.Labels = []string{}
	}
	if payload.Datasets == nil {
		payload.Datasets = []wire.ChartDataset{}
	}
	for i := range payload.Datasets {
		if payload.Datasets[i].Data == nil {
			payload.Datasets[i].Data = []float64{}
		}
	}
	return payload, nil
}

// TableWidget embeds a full Filago Table directly inside a Dashboard or Resource page.
type TableWidget[T any] struct {
	Base[*TableWidget[T]]
	blueprint *table.Blueprint
	repo      data.Repository[T]
	paramsFn  func(ctx context.Context, filters map[string]any) table.RequestParams
}

// NewTableWidget creates a typed TableWidget.
func NewTableWidget[T any](id, heading string, bp *table.Blueprint, repo data.Repository[T]) *TableWidget[T] {
	w := &TableWidget[T]{blueprint: bp, repo: repo}
	w.Base = newBase(w, id, "table")
	return w.WithHeading(heading)
}

// WithParamsFn sets the function that makes the sort, filters, and page of the table.
func (w *TableWidget[T]) WithParamsFn(fn func(ctx context.Context, filters map[string]any) table.RequestParams) *TableWidget[T] {
	w.paramsFn = fn
	return w
}

func (w *TableWidget[T]) Data(ctx context.Context, filters map[string]any) (any, error) {
	var params table.RequestParams
	if w.paramsFn != nil {
		params = w.paramsFn(ctx, filters)
	}
	if params.TenantID == "" {
		params.TenantID, _ = filters["tenant_id"].(string)
	}
	return table.Execute(ctx, w.blueprint, w.repo, params)
}

// CustomWidget delegates rendering to a React component registered in createFilagoReactApp({ widgets }).
type CustomWidget struct {
	Base[*CustomWidget]
	fetch func(ctx context.Context, filters map[string]any) (any, error)
}

// NewCustom creates a CustomWidget pointing to a registered frontend component name.
func NewCustom(id, component string, fetch func(ctx context.Context, filters map[string]any) (any, error)) *CustomWidget {
	w := &CustomWidget{fetch: fetch}
	w.Base = newBase(w, id, "custom")
	w.component = component
	return w
}

func (w *CustomWidget) Data(ctx context.Context, filters map[string]any) (any, error) {
	if w.fetch == nil {
		return nil, nil
	}
	return w.fetch(ctx, filters)
}
