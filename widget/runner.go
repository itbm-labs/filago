package widget

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/broadcast"
	"go.laravel.com/inertia"
	"go.laravel.com/task"

	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/wire"
)

const maxConcurrentWidgets = 8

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
// Data(ctx, filters) concurrently via go.laravel.com/task.Map. A widget whose Data fails
// gets a payload with Failed set, so that one widget cannot block the page. The error of
// the widget goes to the error log.
func EvaluateAll(ctx context.Context, widgets []Widget, filters map[string]any) ([]wire.WidgetPayload, error) {
	visible := filterAndSort(ctx, widgets)
	if len(visible) == 0 {
		return []wire.WidgetPayload{}, nil
	}

	return task.Map(ctx, visible, maxConcurrentWidgets, func(ctx context.Context, w Widget) (wire.WidgetPayload, error) {
		return evaluateOne(ctx, w, filters), nil
	})
}

// BuildInertiaProps returns the Inertia props for widgets on a dashboard. The "widgets" prop
// has all visible widgets in order. A widget with Defer has no data there: its Loading field
// is set, and Inertia loads it after the page as the prop "widget_<id>".
//
// The widgets that have LiveEvents load again when one of their events is broadcast on the
// private channel panelChannel. An empty panelChannel turns that off.
func BuildInertiaProps(ctx context.Context, widgets []Widget, filters map[string]any, panelChannel string) inertia.Props {
	visible := filterAndSort(ctx, widgets)
	var immediate []Widget
	props := inertia.Props{}
	for _, w := range visible {
		if !w.Defer() {
			immediate = append(immediate, w)
			continue
		}
		prop := inertia.Defer(func(ctx context.Context) (wire.WidgetPayload, error) {
			payload := evaluateOne(ctx, w, filters)
			payload.Defer = true
			return payload, nil
		}, "widgets").Rescue()
		props["widget_"+w.ID()] = reloadOnEvents(prop, panelChannel, w)
	}

	props["widgets"] = reloadOnEvents(inertia.Lazy(func(ctx context.Context) ([]wire.WidgetPayload, error) {
		loaded, err := EvaluateAll(ctx, immediate, filters)
		if err != nil {
			return nil, err
		}
		payloads := make([]wire.WidgetPayload, 0, len(visible))
		for _, w := range visible {
			if w.Defer() {
				payload := describe(w)
				payload.Defer = true
				payload.Loading = true
				payloads = append(payloads, payload)
				continue
			}
			payloads = append(payloads, loaded[0])
			loaded = loaded[1:]
		}
		return payloads, nil
	}), panelChannel, immediate...)
	return props
}

// reloadOnEvents loads prop again after each live event of widgets on the private channel.
func reloadOnEvents(prop *inertia.Prop, channelName string, widgets ...Widget) *inertia.Prop {
	channelName = strings.TrimPrefix(strings.TrimSpace(channelName), "private-")
	if channelName == "" {
		return prop
	}
	channel := broadcast.Private(channelName)
	var events []broadcast.Event
	seen := make(map[string]bool)
	for _, w := range widgets {
		for _, name := range w.LiveEvents() {
			if name = strings.TrimSpace(name); name != "" && !seen[name] {
				seen[name] = true
				events = append(events, liveEvent{channel: channel, name: name})
			}
		}
	}
	if len(events) == 0 {
		return prop
	}
	return prop.LiveOn(channel, events...)
}

// filterAndSort returns the widgets that the user can see, in the order of their positions.
func filterAndSort(ctx context.Context, widgets []Widget) []Widget {
	visible := make([]Widget, 0, len(widgets))
	for _, w := range widgets {
		if w != nil && w.CanView(ctx) {
			visible = append(visible, w)
		}
	}
	slices.SortStableFunc(visible, func(a, b Widget) int { return cmp.Compare(a.Sort(), b.Sort()) })
	return visible
}

func evaluateOne(ctx context.Context, w Widget, filters map[string]any) wire.WidgetPayload {
	payload := describe(w)
	data, err := w.Data(ctx, filters)
	if err != nil {
		report.Error(ctx, fmt.Errorf("filago/widget: load %s: %w", w.ID(), err))
		payload.Failed = true
		return payload
	}
	payload.Data = data
	return payload
}

// describe returns the payload of w without its data.
func describe(w Widget) wire.WidgetPayload {
	payload := wire.WidgetPayload{
		ID:           w.ID(),
		Kind:         w.Kind(),
		ColumnSpan:   w.ColumnSpan(),
		Sort:         w.Sort(),
		LiveEvents:   w.LiveEvents(),
		PollInterval: w.PollInterval(),
	}
	if hh, ok := w.(HasHeading); ok {
		payload.Heading = hh.Heading()
	}
	if hc, ok := w.(HasComponent); ok {
		payload.Component = hc.Component()
	}
	return payload
}
