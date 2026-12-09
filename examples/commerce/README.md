# Filago Commerce Example

A self-contained example demonstrating an idiomatic **Filago** admin panel built for Official Laravel Go (`go.laravel.com`):

- **Enum Auto-Detection:** `OrderStatus` implements `filago.HasLabel`, `filago.HasColor`, and `filago.HasIcon`.
- **Generic `Resource[T]`:** `OrderResource` (full CRUD, ListRecords tabs, reactive VAT toggle, Infolist, inline status editing with validation rollback, and a custom lazy `Refund` Action) and `CustomerResource` (Simple Modal Resource mode).
- **RelationManager:** `Order -> LineItems` (`has_many`) rendered as a tabbed sub-table on `Filago/ResourceView`.
- **Clusters & Custom Pages:** `Settings` cluster grouping `Billing Settings`.
- **Widgets & Plugins:** `StatsOverviewWidget` computing live KPIs and `EnvironmentBannerPlugin` injecting a `panels::topbar.end` Render Hook.
- **Multi-Tenancy:** `NewMultiTenantAdminPanel` demonstrates path-slug tenant scoping (`TenantProvider`) with end-to-end cross-tenant isolation tests.

## Run Tests

```bash
go test -race -v ./examples/commerce/...
```
