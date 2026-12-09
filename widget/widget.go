// Package widget implements Filago's Dashboard and Resource page widgets
// (StatsOverview, Chart, TableWidget, CustomWidget) with concurrent data fetching
// via go.laravel.com/task and Inertia Defer/Live integration.
package widget

import (
	"context"

	"github.com/itbm-labs/filago/data"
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

// Base provides fluent configuration shared by StatsOverview, Chart, TableWidget, and Custom widgets.
type Base struct {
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

func newBase(id, kind string) Base {
	return Base{
		id:         id,
		kind:       kind,
		columnSpan: wire.ResponsiveSpan{Default: 12},
	}
}

func (b Base) ID() string                      { return b.id }
func (b Base) Kind() string                    { return b.kind }
func (b Base) Heading() string                 { return b.heading }
func (b Base) Component() string               { return b.component }
func (b Base) ColumnSpan() wire.ResponsiveSpan { return b.columnSpan }
func (b Base) Sort() int                       { return b.sort }
func (b Base) Defer() bool                     { return b.deferLoad }
func (b Base) LiveEvents() []string            { return b.liveEvents }
func (b Base) PollInterval() string            { return b.pollInterval }

func (b Base) CanView(ctx context.Context) bool {
	if b.canViewFn == nil {
		return true
	}
	return b.canViewFn(ctx)
}

// Stat builds one KPI card for StatsOverviewWidget.
func Stat(label, value string) wire.StatItem {
	return wire.StatItem{Label: label, Value: value}
}

// StatsOverviewWidget renders a responsive grid of KPI stat cards.
type StatsOverviewWidget struct {
	Base
	fetch func(ctx context.Context, filters map[string]any) ([]wire.StatItem, error)
}

// NewStatsOverview creates a StatsOverviewWidget.
func NewStatsOverview(id string, fetch func(ctx context.Context, filters map[string]any) ([]wire.StatItem, error)) *StatsOverviewWidget {
	return &StatsOverviewWidget{
		Base:  newBase(id, "stats_overview"),
		fetch: fetch,
	}
}

func (w *StatsOverviewWidget) WithHeading(h string) *StatsOverviewWidget { w.heading = h; return w }
func (w *StatsOverviewWidget) WithSort(s int) *StatsOverviewWidget       { w.sort = s; return w }
func (w *StatsOverviewWidget) WithColumnSpan(s wire.ResponsiveSpan) *StatsOverviewWidget {
	w.columnSpan = s
	return w
}
func (w *StatsOverviewWidget) WithCanView(fn func(context.Context) bool) *StatsOverviewWidget {
	w.canViewFn = fn
	return w
}
func (w *StatsOverviewWidget) WithDefer(v ...bool) *StatsOverviewWidget {
	w.deferLoad = len(v) == 0 || v[0]
	return w
}
func (w *StatsOverviewWidget) WithLiveEvents(events ...string) *StatsOverviewWidget {
	w.liveEvents = append(w.liveEvents, events...)
	return w
}
func (w *StatsOverviewWidget) WithPollInterval(interval string) *StatsOverviewWidget {
	w.pollInterval = interval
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
	Base
	fetch func(ctx context.Context, filters map[string]any) (wire.ChartPayload, error)
}

// NewChart creates a ChartWidget.
func NewChart(id, heading string, fetch func(ctx context.Context, filters map[string]any) (wire.ChartPayload, error)) *ChartWidget {
	b := newBase(id, "chart")
	b.heading = heading
	b.columnSpan = wire.ResponsiveSpan{Default: 12, LG: 6}
	return &ChartWidget{Base: b, fetch: fetch}
}

func (w *ChartWidget) WithSort(s int) *ChartWidget                       { w.sort = s; return w }
func (w *ChartWidget) WithColumnSpan(s wire.ResponsiveSpan) *ChartWidget { w.columnSpan = s; return w }
func (w *ChartWidget) WithCanView(fn func(context.Context) bool) *ChartWidget {
	w.canViewFn = fn
	return w
}
func (w *ChartWidget) WithDefer(v ...bool) *ChartWidget {
	w.deferLoad = len(v) == 0 || v[0]
	return w
}
func (w *ChartWidget) WithLiveEvents(events ...string) *ChartWidget {
	w.liveEvents = append(w.liveEvents, events...)
	return w
}
func (w *ChartWidget) WithPollInterval(interval string) *ChartWidget {
	w.pollInterval = interval
	return w
}

func (w *ChartWidget) Data(ctx context.Context, filters map[string]any) (any, error) {
	if w.fetch == nil {
		return wire.ChartPayload{
			Labels:   []string{},
			Datasets: []wire.ChartDataset{},
		}, nil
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
	} else {
		for i := range payload.Datasets {
			if payload.Datasets[i].Data == nil {
				payload.Datasets[i].Data = []float64{}
			}
		}
	}
	return payload, nil
}

// TableWidget embeds a full Filago Table directly inside a Dashboard or Resource page.
type TableWidget[T any] struct {
	Base
	blueprint *table.Blueprint
	repo      data.Repository[T]
	paramsFn  func(ctx context.Context, filters map[string]any) table.RequestParams
}

// NewTableWidget creates a typed TableWidget.
func NewTableWidget[T any](id, heading string, bp *table.Blueprint, repo data.Repository[T]) *TableWidget[T] {
	b := newBase(id, "table")
	b.heading = heading
	return &TableWidget[T]{
		Base:      b,
		blueprint: bp,
		repo:      repo,
	}
}

func (w *TableWidget[T]) WithSort(s int) *TableWidget[T] { w.sort = s; return w }
func (w *TableWidget[T]) WithColumnSpan(s wire.ResponsiveSpan) *TableWidget[T] {
	w.columnSpan = s
	return w
}
func (w *TableWidget[T]) WithCanView(fn func(context.Context) bool) *TableWidget[T] {
	w.canViewFn = fn
	return w
}
func (w *TableWidget[T]) WithDefer(v ...bool) *TableWidget[T] {
	w.deferLoad = len(v) == 0 || v[0]
	return w
}
func (w *TableWidget[T]) WithLiveEvents(events ...string) *TableWidget[T] {
	w.liveEvents = append(w.liveEvents, events...)
	return w
}
func (w *TableWidget[T]) WithPollInterval(interval string) *TableWidget[T] {
	w.pollInterval = interval
	return w
}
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
		if tid, ok := filters["tenant_id"].(string); ok {
			params.TenantID = tid
		}
	}
	return table.Execute(ctx, w.blueprint, w.repo, params)
}

// CustomWidget delegates rendering to a custom React/Vue component registered in createFilagoApp({ widgets }).
type CustomWidget struct {
	Base
	fetch func(ctx context.Context, filters map[string]any) (any, error)
}

// NewCustom creates a CustomWidget pointing to a registered frontend component name.
func NewCustom(id, component string, fetch func(ctx context.Context, filters map[string]any) (any, error)) *CustomWidget {
	b := newBase(id, "custom")
	b.component = component
	return &CustomWidget{Base: b, fetch: fetch}
}

func (w *CustomWidget) WithHeading(h string) *CustomWidget { w.heading = h; return w }
func (w *CustomWidget) WithSort(s int) *CustomWidget       { w.sort = s; return w }
func (w *CustomWidget) WithColumnSpan(s wire.ResponsiveSpan) *CustomWidget {
	w.columnSpan = s
	return w
}
func (w *CustomWidget) WithCanView(fn func(context.Context) bool) *CustomWidget {
	w.canViewFn = fn
	return w
}
func (w *CustomWidget) WithDefer(v ...bool) *CustomWidget {
	w.deferLoad = len(v) == 0 || v[0]
	return w
}
func (w *CustomWidget) WithLiveEvents(events ...string) *CustomWidget {
	w.liveEvents = append(w.liveEvents, events...)
	return w
}
func (w *CustomWidget) WithPollInterval(interval string) *CustomWidget {
	w.pollInterval = interval
	return w
}

func (w *CustomWidget) Data(ctx context.Context, filters map[string]any) (any, error) {
	if w.fetch == nil {
		return nil, nil
	}
	return w.fetch(ctx, filters)
}
