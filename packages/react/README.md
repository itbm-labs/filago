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
  hooks: {
    // A component name (for a server-side p.RenderHook entry) or a slot name.
    EnvironmentBadge,
    'panels::footer': SupportLinks,
  },
  router,
});
```

Wrap your Inertia root app in `<FilagoProvider registry={filago}>` and resolve page names with `filago.resolvePage(name)`. Access the active registry and SPA router in custom components via `useFilagoRegistry()` and `useFilagoRouter()`.

## Built-in Inertia Page Shells

- `Filago/Dashboard` (`DashboardPage`) — concurrent widgets, deferred `widget_*` props, shared filters form, lazy header actions, and live Reverb/polling refreshes.
- `Filago/ResourceIndex` (`ResourceIndexPage`) — `TableRenderer` with localized search, 3-state sort (`aria-sort`), tabs, `FormFilter`/`QueryBuilderInput`, `Split`/`Stack`/`Panel` layout columns, `CardGrid`, DnD row reordering, column reordering (`reorderable_columns`), inline cell mutations with rollback, `ActionGroup` dropdowns, bulk select-all across pages, numbered offset pagination, per-row `classes`, `empty_state.actions`, and focus-trapped reactive `ActionModalStack`.
- `Filago/ResourceForm` (`ResourceFormPage`) — JSON form submission, SPA + browser unsaved-changes guards, reactive `Live()` evaluation, server-validated `Wizard` steps, all 25 form fields (including `FusedGroup`, calendar popover, `TableSelect`, `ModalTableSelect`, syntax-highlighted code editor, WYSIWYG `RichEditor` with inline link bar, `BuilderField`, `Repeater`, `KeyValue`, `TagsInput`, accessible combobox `Select`, `FileUpload` with client validation + `ImageEditor` & delete, and `CustomField`/`ViewField`), record sub-navigation, interactive relation tabs, and 422 error mapping.
- `Filago/ResourceView` (`ResourceViewPage`) — all Infolist entries (`TextEntry` with defence-in-depth `sanitizeHtml`, `IconEntry`, `ImageEntry`, `ColorEntry`, `CodeEntry`, `KeyValueEntry`, `RepeatableEntry`, `CustomEntry`/`ViewEntry`), interactive `RelationManager` tabs, record sub-navigation, and header actions.
- `Filago/Auth` (`AuthPage`) — Login, Registration, Password Reset request & confirmation, Email Verification, interactive forced MFA enrolment (with QR SVG setup), TOTP/recovery challenge, and Email OTP sending.
- `Filago/Profile` (`ProfilePage`) — profile details, password update, TOTP setup (with QR SVG) / enable / password-confirmed disable, and recovery code regeneration.
- `Filago/TenantForm` (`TenantFormPage`) — tenant registration (`/tenants/new`) and tenant profile settings (`/tenant-profile`).
- `Filago/CustomPage` (`CustomPage`) — custom Inertia pages with optional reactive schema forms (`OnSubmit`), SPA unsaved-changes alerts, lazy actions, and header/footer widgets.

## UI Runtime, Accessibility & Design Tokens

- **Shell (`PanelLayout`):** Dynamic full 50–950 `panel.colors` CSS custom properties (`buildThemeVariables`), `dark_mode_brand_logo`, `brand_logo_height`, `font`, `max_content_width`, `layout.topbar` / `layout.navigation` visibility toggles, `"system"` / `"light"` / `"dark"` mode toggle synced to `document.documentElement.classList`, collapsible desktop sidebar & responsive mobile drawer, `FilagoIcon` (outline + solid/mini built-in geometric icons + custom icon registry), `GlobalSearch` (configurable key bindings + result actions), per-toast-timed global toast stack, 9 Render Hook slots, and unread `NotificationDrawer` bell.
- **Translations:** `useTranslate()` returns `t(key, englishText, params)`, and `useLocale()` returns the locale of the panel. `PanelLayout` supplies both. Outside a panel page, use `<TranslationsProvider translations={…} locale="de">`.
- **Job progress:** import and export jobs show one toast each, with links to the download and to the failed rows.
- **Accessibility & Security Utilities:** `useFocusTrap`, `useEscapeKey`, `useOutsideClick`, `useDetailsOutsideClose`, `matchesKeyBinding`, `useActionKeyBindings`, `sanitizeHtml`, `isSafeUrl`, and `safeExtraAttributes`.
- **Widgets (`WidgetGrid`):** KPI cards with SVG sparklines (`StatsOverview`), all 5 native SVG chart types (`line`, `bar`, `area`, `pie`, `doughnut`) with interactive hover tooltips, embedded `TableWidget`, and custom widgets.
- **Styling:** Import `@filago/react/styles.css` for standalone `:root` CSS custom properties (`--fg-primary-50..950`, `--fg-danger-*`, `--fg-success-*`, `--fg-warning-*`, `--fg-info-*`, `--fg-gray-50..950`, `--fg-font-family`, `--fg-max-content-width`), semantic `.fg-*` classes, `:focus-visible` rings, dark mode (`color-scheme: dark`), and RTL logical mirroring (`dir="rtl"`). For Tailwind CSS v4 utility integration, also `@import "@filago/react/theme.css";` in your CSS stylesheet.
