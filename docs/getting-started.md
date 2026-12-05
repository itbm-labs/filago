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
func (u User) FilagoID() string                         { return fmt.Sprint(u.ID) }
func (u User) FilagoName() string                       { return u.Name }
func (u User) FilagoAvatarURL() *string                 { return u.AvatarURL }
func (u User) CanAccessPanel(_ context.Context, _ string) bool { return u.IsAdmin }
```

## 3. Build Your Panel

```go
package panels

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

func Admin(signingKey []byte) *filago.Panel {
	return filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Ops").
		Locale("en-GB", "ltr").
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
		ContextSigner(security.MustHMACSigner(signingKey)).
		UserResolver(func(r *web.Request) (filago.PanelUser, bool) {
			u := auth.User[User](r)
			if u == nil {
				return nil, false
			}
			return *u, true
		}).
		Login().
		MFA()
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
- All panel, auth, sub-protocol, custom page, cluster, and resource routes (`RegisterRoutes`).
- Private Reverb WebSocket channel authorizers (`RegisterChannels`).
- Filago's canonical database migrations (`filago_notifications`, `filago_imports`, `filago_exports`).
- CLI generators (`make:filago-*`) and hourly scheduled cleanup for `filago:prune-tmp-uploads`.

Set `FILAGO_SIGNING_KEY` (or call `Panel.ContextSigner(...)`) in production so context/action tokens remain valid across restarts and replicas. Without it, `Boot()` generates a process-local random key.

Alternatively, mount manually inside `routes/web.go` and `routes/channels.go` via `panel.RegisterRoutes(route)` and `panel.RegisterChannels(channels)`.

## 5. Install & Wire the React Runtime

```bash
npm install @filago/core @filago/react
```

Register Filago's Inertia v3 pages and Tailwind v4 design tokens in your Vite entrypoint:

```tsx
import '@filago/react/styles.css';
import { createFilagoReactApp, FilagoProvider } from '@filago/react';

export const filagoRegistry = createFilagoReactApp({
  fields: {},
  columns: {},
  widgets: {},
  pages: {},
  hooks: {},
});
```

Wrap your Inertia root app in `<FilagoProvider registry={filagoRegistry}>` and resolve page components via `filagoRegistry.resolvePage(name)`.
