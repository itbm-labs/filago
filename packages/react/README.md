# `@filago/react`

React + Inertia v3 + Tailwind CSS v4 admin panel UI runtime for [Filago](https://github.com/itbm-labs/filago).

## Quickstart

```tsx
import '@filago/react/styles.css';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filago = createFilagoReactApp({
  fields: { SignaturePad },
  columns: { SparklineColumn },
  widgets: { LiveMapWidget },
  pages: { CustomAnalyticsPage },
  hooks: { 'panels::topbar.end': EnvironmentBadge },
});
```

## Built-in Inertia Page Shells

- `Filago/Dashboard` — concurrent widgets, deferred `widget_*` props, filters, and chart rendering.
- `Filago/ResourceIndex` — search/sort/tabs/filters/pagination, inline cell mutations, column visibility, row/header/bulk actions, and lazy stacked action modals.
- `Filago/ResourceForm` — JSON form submission, reactive `Live()` evaluation, file-upload staging, relation tabs, and 422 error mapping.
- `Filago/ResourceView` (Infolist + RelationManager tabs + edit/delete actions)
- `Filago/Auth` (Login, Registration, Password Reset, MFA)
- `Filago/CustomPage`

## Design Tokens

Import `@filago/react/styles.css` to load Tailwind CSS v4 `@theme` tokens (`--fg-primary-*`, `--fg-danger-*`, `--fg-success-*`, `--fg-warning-*`, `--fg-info-*`, `--fg-gray-*`), semantic `.fg-*` classes, dark mode, and RTL logical mirroring (`dir="rtl"`).
