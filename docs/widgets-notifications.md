# Widgets, Dashboards & Notifications

## Widgets (`widget`)

Filago provides four built-in widget types implementing `widget.Widget`:

1. **`widget.NewStatsOverview(id, fetch)`**: Responsive KPI cards built with `widget.Stat(label, value)` (including optional `StatItem.Chart` SVG sparklines rendered in `WidgetGrid`).
2. **`widget.NewChart(id, heading, fetch)`**: Returns `wire.ChartPayload` rendered natively as SVG charts across all five types (`line`, `bar`, `area`, `pie`, `doughnut`) with interactive hover tooltips (`fg-chart-tooltip`).
3. **`widget.NewTableWidget[T](id, heading, bp, repo)`**: Embeds a full Filago Table on any dashboard or resource page (also supports `.WithParamsFn`).
4. **`widget.NewCustom(id, component, fetch)`**: Delegates rendering to a custom React component registered in `createFilagoReactApp({ widgets })`.

All widget types support `.WithHeading`, `.WithDefer`, `.WithLiveEvents`, `.WithPollInterval`, `.WithCanView`, `.WithColumnSpan`, and `.WithSort` (from `widget.Base`).

### Concurrency, `inertia.Defer`, Live Events & Dashboard Filters

- `widget.EvaluateAll(ctx, widgets, filters)` filters by `CanView(ctx)`, sorts stably by `Sort()`, and evaluates all widgets concurrently via `go.laravel.com/task.Map` (always returning a non-nil slice so JSON encodes `[]` rather than `null`).
- Mark heavy widgets with `.WithDefer(true)` so that `widget.BuildInertiaProps` wraps them in `inertia.Defer(...).Rescue()`. The page then does not wait for them. When one widget fails, only that widget shows an error, and the error goes to the error log.
- `widget.BuildInertiaProps(ctx, widgets, filters, panelChannel)` also adds `inertia.LiveOn(broadcast.Private(panelChannel), ...)` for widgets declaring `.WithLiveEvents(...)`. Alternatively, attach client polling via `.WithPollInterval("30s")`. A live refresh or a poll also reloads the header and footer widgets of a resource page.
- Use `filago.NewDashboard("Analytics", w1, w2).WithFiltersSchema(bp).WithActions(exportAction).WithCanAccess(authFn)` to expose shared dashboard filter controls (`HasFiltersForm`), lazy header/modal actions (`ActionablePage`), and dashboard access gating on both `GET` and `POST`. The default values of the filter fields apply on the first visit.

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

Set `External: true` on a `wire.NotificationAction` when the browser must open the URL itself, for example to download a file.

Deliver through `notify.LaravelBroadcaster` (`notify.NewLaravelBroadcaster()`):
- **Flash Toasts:** `b.SendFlash(r, n)` appends to Inertia's session flash list so multiple `SendFlash` calls in one request all appear in order (read via `notify.FlashNotifications(r)` and rendered globally by `PanelLayout`).
- **Database Bell Drawer:** Enable on a panel via `panel.DatabaseNotifications(true, "30s")`, which exposes `unread_notifications_count` and optional polling in `PanelConfig`. Persist via `b.SendDatabase(ctx, userID, tenantID, n)` and manage with `notify.ListDatabase`, `notify.CountUnread`, `notify.MarkRead`, `notify.MarkAllRead`, `notify.DeleteDatabase`, and `notify.ClearDatabase` (or HTTP endpoints `GET/DELETE /{panel}/_notifications`, `POST /{panel}/_notifications/read`, and `DELETE /{panel}/_notifications/{id}`).
- **Bell:** The bell is visible only on panels with `DatabaseNotifications`.
- **Import and export progress:** `@filago/react` shows `filago.job.progress` events as one toast for each job, with links to the download and to the failed rows.
- **Real-Time Reverb Push:** `b.SendBroadcast(ctx, panelID, tenantID, userID, n)` pushes `filago.notification.received` to the user's private Reverb channel.
- **Tenant-Wide Invalidation:** `notify.BroadcastResourceChanged(ctx, panelID, tenantID, "orders", "table:orders_index", "widget:revenue_stats")` triggers targeted Inertia reloads across connected clients.

## Built-in Migrations (`notify.Migrations()`)

`filago.Package(...)` automatically registers three migrations:
- `filago_notifications`
- `filago_imports`
- `filago_exports`
