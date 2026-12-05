package widget

import (
	"context"
	"sort"

	"go.laravel.com/inertia"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/wire"
)

// EvaluateAll filters authorized widgets, orders them by Sort(), and fetches their
// Data(ctx, filters) concurrently via go.laravel.com/task.Map.
func EvaluateAll(ctx context.Context, widgets []Widget, filters map[string]any) ([]wire.WidgetPayload, error) {
	visible := filterAndSort(ctx, widgets)
	if len(visible) == 0 {
		return []wire.WidgetPayload{}, nil
	}

	limit := len(visible)
	if limit > 8 {
		limit = 8
	}

	return task.Map(ctx, visible, limit, func(tctx context.Context, w Widget) (wire.WidgetPayload, error) {
		return evaluateOne(tctx, w, filters)
	})
}

// BuildInertiaProps splits immediate and deferred widgets into Inertia v3 props,
// wrapping Defer() widgets in inertia.Defer so initial page loads stay fast while
// skeleton loaders hydrate asynchronously.
func BuildInertiaProps(ctx context.Context, widgets []Widget, filters map[string]any) (inertia.Props, error) {
	visible := filterAndSort(ctx, widgets)
	props := inertia.Props{}

	var immediate []Widget
	var deferred []Widget
	for _, w := range visible {
		if w.Defer() {
			deferred = append(deferred, w)
		} else {
			immediate = append(immediate, w)
		}
	}

	if len(immediate) > 0 {
		evaluated, err := EvaluateAll(ctx, immediate, filters)
		if err != nil {
			return nil, err
		}
		props["widgets"] = evaluated
	} else {
		props["widgets"] = []wire.WidgetPayload{}
	}

	for _, w := range deferred {
		dw := w
		key := "widget_" + dw.ID()
		props[key] = inertia.Defer(func(dctx context.Context) (wire.WidgetPayload, error) {
			return evaluateOne(dctx, dw, filters)
		}, "widgets")
	}

	return props, nil
}

func filterAndSort(ctx context.Context, widgets []Widget) []Widget {
	visible := make([]Widget, 0, len(widgets))
	for _, w := range widgets {
		if w == nil || !w.CanView(ctx) {
			continue
		}
		visible = append(visible, w)
	}
	sort.SliceStable(visible, func(i, j int) bool {
		return visible[i].Sort() < visible[j].Sort()
	})
	return visible
}

func evaluateOne(ctx context.Context, w Widget, filters map[string]any) (wire.WidgetPayload, error) {
	data, err := w.Data(ctx, filters)
	if err != nil {
		return wire.WidgetPayload{}, err
	}
	payload := wire.WidgetPayload{
		ID:           w.ID(),
		Kind:         w.Kind(),
		ColumnSpan:   w.ColumnSpan(),
		Sort:         w.Sort(),
		Defer:        w.Defer(),
		LiveEvents:   w.LiveEvents(),
		PollInterval: w.PollInterval(),
		Data:         data,
	}
	if hh, ok := w.(HasHeading); ok {
		payload.Heading = hh.Heading()
	}
	if hc, ok := w.(HasComponent); ok {
		payload.Component = hc.Component()
	}
	return payload, nil
}
