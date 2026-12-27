# Getting Started

## Prerequisites

- **Go 1.27+**
- **Official Laravel Go (`go.laravel.com v0.2.0+`)**
- **Node.js 22+** with React 18/19, Inertia v3, and Tailwind CSS v4

## 1. Install the Go Module

```bash
go get github.com/itbm-labs/filago
```

## 2. Implement `filago.PanelUser`

Have your Laravel Go user model implement `filago.PanelUser`:

```go
func (u User) FilagoID() string                                { return fmt.Sprint(u.ID) }
func (u User) FilagoName() string                              { return u.Name }
func (u User) FilagoAvatarURL() *string                        { return u.AvatarURL }
func (u User) CanAccessPanel(_ context.Context, _ string) bool { return u.IsAdmin }
```

## 3. Build Your Panel

Use `filago.WithLaravelAuth[models.User](panel, ...)` to wire native Laravel Go session authentication, password reset, email verification, user profile updates, and TOTP MFA in one call (or supply a custom `AuthProvider` via `panel.WithAuthProvider(...)` / lightweight `panel.UserResolver(...)`):

```go
package panels

import (
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

func Admin(signingKey []byte) *filago.Panel {
	p := filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Ops").
		DarkModeBrandLogo("/images/logo-dark.svg").
		BrandLogoHeight("2rem").
		Font("Inter").
		MaxContentWidth("84rem").
		Locale("en-GB", "ltr").
		Translations("en-GB", map[string]string{
			"table.search": "Search records…",
		}).
		DarkMode("system").
		Colors(wire.ColorPalette{
			Primary: "amber",
			Danger:  "rose",
			Success: "emerald",
			Warning: "amber",
			Info:    "sky",
			Gray:    "zinc",
		}).
		StrictAuthorization(true).
		DatabaseTransactions().
		UnsavedChangesAlerts().
		DatabaseNotifications(true, "30s").
		GlobalSearchKeyBindings("mod+k", "/").
		SubNavigationPosition("start").
		NavigationGroups(
			filago.NavGroupConfig{Label: "Shop", Icon: "heroicon-o-shopping-bag", Collapsible: true, Sort: 1},
			filago.NavGroupConfig{Label: "Settings", Icon: "heroicon-o-cog-6-tooth", Collapsible: true, Collapsed: true, Sort: 2},
		).
		NavigationItems(
			wire.NavItem{Label: "Docs", URL: "https://example.com/docs", Icon: "heroicon-o-book-open", External: true, OpenInNewTab: true, Sort: 99},
		).
		ContextSigner(security.MustHMACSigner(signingKey)).
		Login().
		Registration().
		PasswordReset().
		EmailVerification().
		Profile().
		MFA()

	return filago.WithLaravelAuth[models.User](p, filago.LaravelAuthConfig[User]{
		TOTPIssuer: "Acme Ops",
		MFAStore:   filago.NewMemoryMFAStore(), // For development only
		// Optional: SendEmailOTP: func(ctx context.Context, user filago.PanelUser, code string) error { ... }
	})
}
```

Each option has its own requirements. `Boot()` reports an error when one is missing:

- `Login()` and the other sign-in pages need an `AuthProvider`.
- `MFA()` also needs an `MFAStore`. `NewMemoryMFAStore()` loses all data when the process stops, which turns off MFA for each user. In production, store the `filago.MFARecord` values in your database.

A failed sign-in counts towards an attempt limit for the IP address and for the email address. After sign-in, the user returns to the page that they requested.

## 4. Install as a First-Class `laravel.Package`

In `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/commands"
)

func Options() laravel.Options {
	return laravel.Options{
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{})
		},
		Packages: []laravel.Package{
			filago.Package(panels.Admin(signingKey)).
				WithCommands(commands.All()...),
		},
	}
}
```

The `web` middleware group must contain both of these entries:

- `auth.Session[models.User]{}` keeps the user in the session. Without it, sign-in with `WithLaravelAuth` fails with status 500. Use the same user type as in `WithLaravelAuth`.
- `inertia.Middleware{}` renders the pages.

`filago.Package(...)` automatically registers:
- All panel, auth, profile, tenant, sub-protocol, custom page, cluster, and resource routes (`RegisterRoutes`).
- Private Reverb WebSocket channel authorizers (`RegisterChannels`).
- Filago's canonical database migrations (`filago_notifications`, `filago_imports`, `filago_exports`).
- Queue job handlers (`action.Jobs()` — `action.ExportJob` and `action.ImportJob`).
- All 14 CLI generators (`make:filago-*`) and hourly scheduled cleanup for `filago:prune-tmp-uploads`.

Set `FILAGO_SIGNING_KEY` (or call `Panel.ContextSigner(...)`) in production so context/action tokens remain valid across restarts and replicas. Without it, `Boot()` generates a process-local random key.

Alternatively, mount manually inside `routes/web.go` and `routes/channels.go` via `panel.RegisterRoutes(route)` and `panel.RegisterChannels(channels)`.

## 5. Install & Wire the React Runtime

```bash
npm install @filago/core @filago/react
```

Register Filago's Inertia v3 pages, Inertia router, custom extensions, and design tokens in `resources/js/app.tsx` (for Tailwind CSS v4 projects that also want utility tokens, import `@import "@filago/react/theme.css";` in your CSS entry alongside `@filago/react/styles.css`):

```tsx
import '../css/app.css';
import '@filago/react/styles.css';
import type { ComponentType } from 'react';
import { createInertiaApp, router } from '@inertiajs/react';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filagoRegistry = createFilagoReactApp({
  fields: {},
  entries: {},
  columns: {},
  widgets: {},
  pages: {},
  icons: {},
  hooks: {},
  router,
});

const localPages = import.meta.glob('./pages/**/*.{tsx,jsx}', { eager: true }) as Record<
  string,
  { default: ComponentType<any> }
>;

void createInertiaApp({
  serverHead: true,
  resolve: (name) => {
    const filagoPage = filagoRegistry.resolvePage(name);
    if (filagoPage) return filagoPage as ComponentType<any>;
    const match = localPages[`./pages/${name}.tsx`] ?? localPages[`./pages/${name}.jsx`];
    if (!match) throw new Error(`Inertia page not found: ${name}`);
    return match.default;
  },
  withApp: (app) => <FilagoProvider registry={filagoRegistry}>{app}</FilagoProvider>,
});
```

In Official Laravel Go's root view (`resources/views/app.html`), load the entrypoint cleanly so built-in `Filago/*` Inertia pages resolve from the bundle without looking for local `resources/js/pages/Filago/*.tsx` files:

```html
{{viteReactRefresh}}
{{vite "resources/js/app.tsx"}}
```

If linking `@filago/react` from a local workspace during development, add `resolve: { dedupe: ['react', 'react-dom'] }` to `vite.config.ts` so Vite always bundles a single React instance. Passing Inertia's `router` gives every link, table query, form submission, and action reload smooth SPA navigation via `useFilagoRouter()`.
