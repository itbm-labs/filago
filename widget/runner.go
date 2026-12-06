package widget

import (
	"context"
	"sort"
	"strings"

	"go.laravel.com/broadcast"
	"go.laravel.com/inertia"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/wire"
)

// liveEvent adapts a string event name declared on Widget.LiveEvents() to
// go.laravel.com/broadcast.Event for inertia.Prop.LiveOn.
type liveEvent struct {
	channel broadcast.Channel
	name    string
}

func (e liveEvent) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{e.channel}
}

func (e liveEvent) BroadcastAs() string {
	return e.name
}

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
// wrapping Defer() widgets in inertia.Defer(...).Rescue() so initial page loads stay
// fast and a failing deferred widget never crashes the dashboard.
func BuildInertiaProps(ctx context.Context, widgets []Widget, filters map[string]any) (inertia.Props, error) {
	return BuildInertiaPropsWithLive(ctx, widgets, filters, "")
}

// BuildInertiaPropsWithLive builds Inertia v3 props for immediate and deferred widgets,
// chaining .Rescue() on deferred props and wiring inertia.LiveOn(broadcast.Private(panelChannel), ...)
// whenever panelChannel is non-empty and widgets declare LiveEvents().
func BuildInertiaPropsWithLive(ctx context.Context, widgets []Widget, filters map[string]any, panelChannel string) (inertia.Props, error) {
	visible := filterAndSort(ctx, widgets)
	props := inertia.Props{}

	channelName := strings.TrimPrefix(strings.TrimSpace(panelChannel), "private-")
	var liveChannel broadcast.Channel
	if channelName != "" {
		liveChannel = broadcast.Private(channelName)
	}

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
		if channelName != "" {
			if evts := collectLiveEvents(liveChannel, immediate); len(evts) > 0 {
				props["widgets"] = inertia.Lazy(func(context.Context) ([]wire.WidgetPayload, error) {
					return evaluated, nil
				}).LiveOn(liveChannel, evts...)
			} else {
				props["widgets"] = evaluated
			}
		} else {
			props["widgets"] = evaluated
		}
	} else {
		props["widgets"] = []wire.WidgetPayload{}
	}

	for _, w := range deferred {
		dw := w
		key := "widget_" + dw.ID()
		prop := inertia.Defer(func(dctx context.Context) (wire.WidgetPayload, error) {
			return evaluateOne(dctx, dw, filters)
		}, "widgets").Rescue()
		if channelName != "" {
			if evts := toLiveEvents(liveChannel, dw.LiveEvents()); len(evts) > 0 {
				prop = prop.LiveOn(liveChannel, evts...)
			}
		}
		props[key] = prop
	}

	return props, nil
}

func collectLiveEvents(ch broadcast.Channel, widgets []Widget) []broadcast.Event {
	var names []string
	for _, w := range widgets {
		names = append(names, w.LiveEvents()...)
	}
	return toLiveEvents(ch, names)
}

func toLiveEvents(ch broadcast.Channel, names []string) []broadcast.Event {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]broadcast.Event, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, liveEvent{channel: ch, name: name})
	}
	return out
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
