# Multi-Tenancy, Clusters, Plugins & Frontend Extensibility

## Multi-Tenancy (`filago.TenantProvider`)

Implement `filago.Tenant` and `filago.TenantProvider` and attach via `panel.Tenant(provider)`:

- By default, panel routes mount under `/{panel}/{slugParam}/...` (e.g. `/admin/acme/orders`).
- **Subdomain Tenancy (`filago.SubdomainTenantProvider`):** Implement `TenantDomainPattern() string` (e.g. `"{tenant}.example.com"`) on your `TenantProvider` to mount tenant-scoped panel routes on a subdomain without a path slug prefix.
- **Tenant Registration (`filago.TenantRegistrar`):** Implement `RegisterTenantSchema()` and `CreateTenant(ctx, user, state)` to mount `GET/POST /{panel}/tenants/new` (rendered via `Filago/TenantForm`). Live fields, option search, and uploads work in this form.
- **Panel URL:** `/{panel}` opens the first tenant of the user. A user without a tenant goes to the registration page, or gets `403` when the panel has no registration page.
- **Tenant Profile (`filago.TenantProfileProvider`):** Implement `TenantProfileSchema()`, `HydrateTenant`, and `UpdateTenant` to mount `GET/PUT {base}/tenant-profile` (rendered via `Filago/TenantForm`).
- **Tenant Billing (`filago.TenantBillingProvider`):** Implement `BillingURL(ctx, tenant)` and `EnsureSubscribed(r, tenant)` to expose `auth.tenant_billing_url` in the tenant menu and enforce subscription access inside Panel middleware.
- **Tenant Menu Customization:** Add workspace dropdown items with `panel.TenantMenuItems(items...)`.
- **Isolation Guarantees:** Every request resolves and authorizes tenant membership before invoking any handler or sub-protocol endpoint (`403` on cross-tenant access), binds `TenantID` inside HMAC `ContextClaims`, and scopes Reverb channels to `filago.{panel}.tenant.{tenant}.broadcast` and `filago.{panel}.tenant.{tenant}.user.{user}`. Resources scope queries to the active tenant by default; return `false` from `IsScopedToTenant()` on any global resource to opt out.

## Navigation & Clusters (`filago.Cluster`)

Customize panel navigation using:
- `panel.NavigationGroups(filago.NavGroupConfig{Label: "Shop", Icon: "heroicon-o-shopping-bag", Collapsible: true, Collapsed: false, Sort: 1})`
- `panel.NavigationItems(wire.NavItem{Label: "Status", URL: "https://status.example.com", External: true, OpenInNewTab: true})`
- `panel.UserMenuItems(...)` and `panel.SubNavigationPosition("start" | "end" | "top")`

Group related resources and pages under a shared URL prefix, redirect landing route, and secondary sub-navigation bar:

```go
panel.Clusters(filago.Cluster{
	Slug:  "settings",
	Title: "Settings",
	Icon:  "heroicon-o-cog-6-tooth",
})
```

`Boot()` reports an error when a resource or page uses an unknown cluster. The cluster URL opens the first item that the user can access.

Implement `ClusterSlug() string` on a `Resource[T]` or call `.ClusterSlug("settings")` on `filago.NewPage(...)`.

## Plugins (`filago.Plugin`) & Render Hooks

External Go modules extend panels cleanly without forking Filago:

```go
type AuditPlugin struct{}

func (*AuditPlugin) ID() string { return "audit" }
func (*AuditPlugin) Register(p *filago.Panel) error {
	p.RenderHook("panels::topbar.end", func(ctx context.Context) (wire.RenderHookEntry, bool) {
		return wire.RenderHookEntry{Component: "EnvironmentBadge", Props: map[string]any{"env": "prod"}}, true
	})
	return nil
}
func (*AuditPlugin) Boot(p *filago.Panel) error { return nil }
```

Available built-in shell Render Hook slots:
- `panels::topbar.start`, `panels::topbar.end`
- `panels::sidebar.nav.start`, `panels::sidebar.nav.end`
- `panels::page.start`, `panels::page.end`
- `panels::content.start`, `panels::content.end`
- `panels::footer`

## Frontend Extensibility (`@filago/react`)

Register custom React components, icons, Render Hooks, and your Inertia v3 router without forking `@filago/react`:

```tsx
import { router } from '@inertiajs/react';
import { createFilagoReactApp } from '@filago/react';

export const registry = createFilagoReactApp({
  fields: { SignaturePad },
  entries: { MapEntry },
  columns: { SparklineColumn },
  widgets: { LiveMapWidget },
  pages: { CustomAnalyticsPage },
  icons: { 'brand-mark': BrandMarkIcon },
  hooks: {
    // Rendered where a server-side p.RenderHook returns Component: "EnvironmentBadge".
    EnvironmentBadge,
    // Always rendered in this slot, without a server-side hook.
    'panels::footer': SupportLinks,
  },
  router,
});
```

`hooks` accepts two types of key:
- **A component name:** the component renders when `p.RenderHook` returns an entry with that `Component`, and receives the entry's `Props`.
- **A slot name:** the component always renders in that slot, and the server is not involved.

- Translate the texts of your components with `const t = useTranslate()` and `t('ui.my_text', 'English text')`. `useLocale()` returns the locale of the panel for `Intl` functions. The built-in pages set the translations. For components outside a panel page, use `<TranslationsProvider translations={…} locale="de">`.
- Access the active registry with `useFilagoRegistry()` and the SPA router with `useFilagoRouter()`.
- Render built-in geometric SVG icons (outline & solid/mini variants) or registered custom icons with `<FilagoIcon name="heroicon-o-home" />`.

### Dynamic Themes, Branding, Dark Mode, Responsive Shell & RTL / i18n

- `PanelLayout` dynamically applies `panel.colors` via `buildThemeVariables(...)` onto full 50–950 CSS custom properties, honors `DarkModeBrandLogo`, `BrandLogoHeight`, `Font`, `MaxContentWidth`, `Topbar(false)`, `Navigation(false)`, `GlobalSearchKeyBindings`, and `UnsavedChangesAlerts` (blocking both browser reload and SPA router transitions), supports `"system"` (tracking `prefers-color-scheme` and syncing `document.documentElement.classList.toggle('dark', ...)`), `"light"`, and `"dark"` modes, provides a responsive mobile drawer, renders per-toast-timed global flash notifications, and displays the unread notification bell counter.
- Set `panel.Locale("ar", "rtl")` to mirror the entire shell via `dir="rtl"` and CSS logical properties, and provide translated server + UI strings via `panel.Translator(...)` or `panel.Translations(locale, messages)`.
- Set `panel.ViteTheme("resources/css/admin-theme.css")`, scaffold a panel theme with `laravel make:filago-theme <panel>`, and import `@filago/react/theme.css` (Tailwind CSS v4 `@theme` design tokens) alongside `@filago/react/styles.css`.
- See `examples/commerce` (`NewMultiTenantAdminPanel`) for a complete multi-tenant panel with cross-tenant isolation tests.

## Standalone Tables & Schemas

Render Filago Tables or Schemas on any standard Laravel Go Inertia page outside a Panel:

```go
tbl, err := filago.RenderTable(r, myTableBlueprint, myRepo)
form, err := filago.RenderSchema(r, myFormBlueprint, initialState, contextToken)
```

On the page, show them with the `TableRenderer` and `SchemaRenderer` components of `@filago/react`.
