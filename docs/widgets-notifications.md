# Widgets, Dashboards & Notifications

## Widgets (`widget`)

Filago provides four built-in widget types implementing `widget.Widget`:

1. **`widget.NewStatsOverview(id, fetch)`**: Responsive KPI cards built with `widget.Stat(label, value)`.
2. **`widget.NewChart(id, heading, fetch)`**: Returns `wire.ChartPayload` (`line`, `bar`, `area`, `pie`, `doughnut`).
3. **`widget.NewTableWidget[T](id, heading, bp, repo)`**: Embeds a full Filago Table on any dashboard or resource page.
4. **`widget.NewCustom(id, component, fetch)`**: Delegates rendering to a custom React component registered in `createFilagoReactApp({ widgets })`.

### Concurrency, `inertia.Defer` & Dashboard Filters

- `widget.EvaluateAll(ctx, widgets, filters)` filters by `CanView(ctx)`, sorts stably by `Sort()`, and evaluates all widgets concurrently via `go.laravel.com/task.Map`.
- Mark heavy widgets with `.WithDefer(true)` so `widget.BuildInertiaProps` wraps them in `inertia.Defer(...)` for non-blocking initial page loads.
- Attach real-time Reverb event names via `.WithLiveEvents("filago.resource.changed")` or polling via `.WithPollInterval("30s")`.
- Use `filago.NewDashboard("Analytics", w1, w2).WithFiltersSchema(bp)` to expose shared dashboard filter controls (`HasFiltersForm`).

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

Deliver through `notify.LaravelBroadcaster`:
- **Flash Toast:** `b.SendFlash(r, n)` (uses `inertia.Flash`).
- **Database Bell Drawer:** `b.SendDatabase(ctx, userID, tenantID, n)` (persists to `filago_notifications`; read via `notify.ListDatabase`, `notify.MarkRead`, `notify.MarkAllRead`, or `GET/POST /{panel}/_notifications`).
- **Real-Time Reverb Push:** `b.SendBroadcast(ctx, panelID, tenantID, userID, n)` pushes `filago.notification.received` to the user's private Reverb channel.
- **Tenant-Wide Invalidation:** `notify.BroadcastResourceChanged(ctx, panelID, tenantID, "orders", "table:orders_index", "widget:revenue_stats")` triggers targeted Inertia reloads across connected clients.

## Built-in Migrations (`notify.Migrations()`)

`filago.Package(...)` automatically registers three migrations:
- `filago_notifications`
- `filago_imports`
- `filago_exports`
