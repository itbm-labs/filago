# `@filago/react`

React + Inertia v3 + Tailwind CSS v4 admin panel UI runtime for [Filago](https://github.com/itbm-labs/filago).

## Quickstart

```tsx
import '@filago/react/styles.css';
import { router } from '@inertiajs/react';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filago = createFilagoReactApp({
  fields: { SignaturePad },
  entries: { MapEntry },
  columns: { SparklineColumn },
  widgets: { LiveMapWidget },
  pages: { CustomAnalyticsPage },
  icons: { 'brand-mark': BrandMarkIcon },
  hooks: { 'panels::topbar.end': EnvironmentBadge },
  router,
});
```

Wrap your Inertia root app in `<FilagoProvider registry={filago}>` and resolve page names with `filago.resolvePage(name)`. Access the active registry and SPA router in custom components via `useFilagoRegistry()` and `useFilagoRouter()`.

## Built-in Inertia Page Shells

- `Filago/Dashboard` (`DashboardPage`) — concurrent widgets, deferred `widget_*` props, shared filters form, lazy header actions, and live Reverb/polling refreshes.
- `Filago/ResourceIndex` (`ResourceIndexPage`) — `TableRenderer` with search, sort, tabs, `FormFilter`/`QueryBuilderInput`, `Split`/`Stack`/`Panel` layout columns, `CardGrid`, DnD row reordering, inline cell mutations with rollback, `ActionGroup` dropdowns, bulk select-all across pages, and reactive `ActionModalStack`.
- `Filago/ResourceForm` (`ResourceFormPage`) — JSON form submission, reactive `Live()` evaluation, server-validated `Wizard` steps, all 22 form fields (including WYSIWYG `RichEditor`, `BuilderField`, `Repeater`, `KeyValue`, `TagsInput`, searchable/multi `Select`, `FileUpload` with `ImageEditor` & delete), record sub-navigation, interactive relation tabs, and 422 error mapping.
- `Filago/ResourceView` (`ResourceViewPage`) — all Infolist entries (`TextEntry`, `IconEntry`, `ImageEntry`, `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry`, `CustomEntry`), interactive `RelationManager` tabs, record sub-navigation, and header actions.
- `Filago/Auth` (`AuthPage`) — Login, Registration, Password Reset request & confirmation, Email Verification, and MFA challenge.
- `Filago/Profile` (`ProfilePage`) — profile details, password update, TOTP setup/enable/disable, and recovery code regeneration.
- `Filago/TenantForm` (`TenantFormPage`) — tenant registration (`/tenants/new`) and tenant profile settings (`/tenant-profile`).
- `Filago/CustomPage` (`CustomPage`) — custom Inertia pages with optional reactive schema forms (`OnSubmit`), lazy actions, and header/footer widgets.

## UI Runtime & Design Tokens

- **Shell (`PanelLayout`):** Dynamic `panel.colors` CSS custom properties (`buildThemeVariables`), `"system"` / `"light"` / `"dark"` mode toggle, collapsible desktop sidebar & responsive mobile drawer, `FilagoIcon` (built-in Heroicons + custom icon registry), `GlobalSearch` (`Cmd+K`), global toast stack, and unread `NotificationDrawer` bell.
- **Widgets (`WidgetGrid`):** KPI cards with SVG sparklines (`StatsOverview`), all 5 native SVG chart types (`line`, `bar`, `area`, `pie`, `doughnut`), embedded `TableWidget`, and custom widgets.
- **Styling:** Import `@filago/react/styles.css` to load standalone `:root` CSS custom properties (`--fg-primary-*`, `--fg-danger-*`, `--fg-success-*`, `--fg-warning-*`, `--fg-info-*`, `--fg-gray-*`), semantic `.fg-*` classes, dark mode, and RTL logical mirroring (`dir="rtl"`), compatible with Vite + LightningCSS and Tailwind CSS v4 without extra CSS preprocessing.
