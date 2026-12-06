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

Use `filago.WithLaravelAuth[User](panel, ...)` to wire native Laravel Go session authentication, password reset, email verification, user profile updates, and TOTP MFA in one call (or supply a custom `AuthProvider` via `panel.WithAuthProvider(...)` / lightweight `panel.UserResolver(...)`):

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
		Locale("en-GB", "ltr").
		DarkMode("system").
		Colors(wire.ColorPalette{
			Primary: "amber",
			Danger:  "rose",
			Success: "emerald",
			Warning: "amber",
			Info:    "sky",
			Gray:    "zinc",
		}).
		DatabaseTransactions().
		UnsavedChangesAlerts().
		DatabaseNotifications(true, "30s").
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

	return filago.WithLaravelAuth[User](p, filago.LaravelAuthConfig[User]{
		TOTPIssuer: "Acme Ops",
		MFAStore:   filago.NewMemoryMFAStore(), // Replace with a DB-backed filago.MFAStore in production
	})
}
```

## 4. Install as a First-Class `laravel.Package`

In `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"
	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/commands"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			filago.Package(panels.Admin(signingKey)).
				WithCommands(commands.All()...),
		},
	}
}
```

`filago.Package(...)` automatically registers:
- All panel, auth, profile, tenant, sub-protocol, custom page, cluster, and resource routes (`RegisterRoutes`).
- Private Reverb WebSocket channel authorizers (`RegisterChannels`).
- Filago's canonical database migrations (`filago_notifications`, `filago_imports`, `filago_exports`).
- Queue job handlers (`action.Jobs()` — `action.ExportJob` and `action.ImportJob`).
- CLI generators (`make:filago-*`) and hourly scheduled cleanup for `filago:prune-tmp-uploads`.

Set `FILAGO_SIGNING_KEY` (or call `Panel.ContextSigner(...)`) in production so context/action tokens remain valid across restarts and replicas. Without it, `Boot()` generates a process-local random key.

Alternatively, mount manually inside `routes/web.go` and `routes/channels.go` via `panel.RegisterRoutes(route)` and `panel.RegisterChannels(channels)`.

## 5. Install & Wire the React Runtime

```bash
npm install @filago/core @filago/react
```

Register Filago's Inertia v3 pages, Inertia router, custom extensions, and Tailwind v4 design tokens in your Vite entrypoint:

```tsx
import '@filago/react/styles.css';
import { router } from '@inertiajs/react';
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
```

Wrap your Inertia root app in `<FilagoProvider registry={filagoRegistry}>` and resolve page components via `filagoRegistry.resolvePage(name)`. Passing Inertia's `router` gives every link, table query, form submission, and action reload smooth SPA navigation via `useFilagoRouter()`.
