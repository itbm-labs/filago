# Widgets, Dashboards & Notifications

## Widgets (`widget`)

Filago provides four built-in widget types implementing `widget.Widget`:

1. **`widget.NewStatsOverview(id, fetch)`**: Responsive KPI cards built with `widget.Stat(label, value)` (including optional `StatItem.Chart` SVG sparklines rendered in `WidgetGrid`).
2. **`widget.NewChart(id, heading, fetch)`**: Returns `wire.ChartPayload` rendered natively as SVG charts across all five types (`line`, `bar`, `area`, `pie`, `doughnut`) with interactive hover tooltips (`fg-chart-tooltip`).
3. **`widget.NewTableWidget[T](id, heading, bp, repo)`**: Embeds a full Filago Table on any dashboard or resource page (supports `.WithParamsFn`, `.WithDefer`, `.WithLiveEvents`, `.WithPollInterval`, `.WithCanView`, `.WithColumnSpan`, `.WithSort`).
4. **`widget.NewCustom(id, component, fetch)`**: Delegates rendering to a custom React component registered in `createFilagoReactApp({ widgets })` (supports `.WithHeading`, `.WithDefer`, `.WithLiveEvents`, `.WithPollInterval`, `.WithCanView`, `.WithColumnSpan`, `.WithSort`).

### Concurrency, `inertia.Defer`, Live Events & Dashboard Filters

- `widget.EvaluateAll(ctx, widgets, filters)` filters by `CanView(ctx)`, sorts stably by `Sort()`, and evaluates all widgets concurrently via `go.laravel.com/task.Map` (always returning a non-nil slice so JSON encodes `[]` rather than `null`).
- Mark heavy widgets with `.WithDefer(true)` so `widget.BuildInertiaProps` and `widget.BuildInertiaPropsWithLive` wrap them in `inertia.Defer(...).Rescue()`—keeping initial page loads non-blocking and ensuring a failing deferred widget never crashes the dashboard.
- Use `widget.BuildInertiaPropsWithLive(ctx, widgets, filters, panelChannel)` to wire `inertia.LiveOn(broadcast.Private(panelChannel), ...)` for widgets declaring `.WithLiveEvents(...)`, or attach client polling via `.WithPollInterval("30s")`. A live refresh or a poll also reloads the header and footer widgets of a resource page.
- Use `filago.NewDashboard("Analytics", w1, w2).WithFiltersSchema(bp).WithActions(exportAction).WithCanAccess(authFn)` to expose shared dashboard filter controls (`HasFiltersForm`), lazy header/modal actions (`ActionablePage`), and dashboard access gating on both `GET` and `POST`.

## Notifications (`notify`)

Build notifications fluently:

```go
n := notify.Success("Export ready").
	Body("10,000 order rows exported.").
	Persistent().
	Action(wire.NotificationAction{
		Name:  "download",
		Label: "Download CSV",
		URL:   downloadURL,
	}).
	Build()
```

Deliver through `notify.LaravelBroadcaster` (`notify.NewLaravelBroadcaster()`):
- **Flash Toasts:** `b.SendFlash(r, n)` appends to Inertia's session flash list so multiple `SendFlash` calls in one request all appear in order (read via `notify.FlashNotifications(r)` and rendered globally by `PanelLayout`).
- **Database Bell Drawer:** Enable on a panel via `panel.DatabaseNotifications(true, "30s")`, which exposes `unread_notifications_count` and optional polling in `PanelConfig`. Persist via `b.SendDatabase(ctx, userID, tenantID, n)` and manage with `notify.ListDatabase`, `notify.CountUnread`, `notify.MarkRead`, `notify.MarkAllRead`, `notify.DeleteDatabase`, and `notify.ClearDatabase` (or HTTP endpoints `GET/DELETE /{panel}/_notifications`, `POST /{panel}/_notifications/read`, and `DELETE /{panel}/_notifications/{id}`).
- **Real-Time Reverb Push:** `b.SendBroadcast(ctx, panelID, tenantID, userID, n)` pushes `filago.notification.received` to the user's private Reverb channel.
- **Tenant-Wide Invalidation:** `notify.BroadcastResourceChanged(ctx, panelID, tenantID, "orders", "table:orders_index", "widget:revenue_stats")` triggers targeted Inertia reloads across connected clients.

## Built-in Migrations (`notify.Migrations()`)

`filago.Package(...)` automatically registers three migrations:
- `filago_notifications`
- `filago_imports`
- `filago_exports`
