package filago

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
)

// PackageConfig configures optional behavior when installing Filago via laravel.Options.Packages.
type PackageConfig struct {
	Panels            []*Panel
	Commands          []laravel.Command
	IncludeMigrations bool
	PruneUploadsAfter time.Duration
}

// FilagoPackage implements go.laravel.com.Package for one-line Laravel Go installation:
//
//	laravel.Options{
//	    Packages: []laravel.Package{filago.Package(panels.Admin())},
//	}
type FilagoPackage struct {
	cfg PackageConfig
}

// Package creates a first-class laravel.Package mounting one or more Filago Panels,
// Reverb channels, and Filago database migrations.
func Package(panels ...*Panel) *FilagoPackage {
	return &FilagoPackage{
		cfg: PackageConfig{
			Panels:            panels,
			IncludeMigrations: true,
			PruneUploadsAfter: 24 * time.Hour,
		},
	}
}

// PackageWithConfig creates a customized FilagoPackage.
func PackageWithConfig(cfg PackageConfig) *FilagoPackage {
	return &FilagoPackage{cfg: cfg}
}

// WithCommands attaches CLI commands (e.g., commands.All()) to the FilagoPackage.
func (fp *FilagoPackage) WithCommands(cmds ...laravel.Command) *FilagoPackage {
	fp.cfg.Commands = append(fp.cfg.Commands, cmds...)
	return fp
}

// WithoutMigrations disables automatic registration of Filago's built-in migrations.
func (fp *FilagoPackage) WithoutMigrations() *FilagoPackage {
	fp.cfg.IncludeMigrations = false
	return fp
}

// Panels returns the registered panels on this package instance.
func (fp *FilagoPackage) Panels() []*Panel {
	return fp.cfg.Panels
}

// From retrieves the registered *FilagoPackage service from any Laravel Go context.
func From(ctx context.Context) *FilagoPackage {
	return laravel.ServicesOf[*FilagoPackage](ctx)
}

// Register satisfies go.laravel.com.Package. It is idempotent because Laravel Go
// may call Register multiple times (e.g., during laravel.Migrations).
func (fp *FilagoPackage) Register(app *laravel.Registrar) error {
	app.Services(fp)
	app.Jobs(action.Jobs()...)

	if fp.cfg.IncludeMigrations {
		app.Migrations(notify.Migrations()...)
	}

	if len(fp.cfg.Commands) > 0 {
		app.Commands(fp.cfg.Commands...)
	}

	for _, panel := range fp.cfg.Panels {
		p := panel
		if err := p.Boot(); err != nil {
			return fmt.Errorf("filago: boot panel %q: %w", p.ID(), err)
		}

		app.Web(func(route *routing.Router, _ *config.Config) {
			if err := p.RegisterRoutes(route); err != nil {
				panic(err)
			}
		})

		app.Channels(func(ch *routing.Channels) {
			p.RegisterChannels(ch)
		})
	}

	// Schedule automatic pruning of abandoned filago-tmp/ uploads when configured.
	if fp.cfg.PruneUploadsAfter > 0 {
		maxAge := fp.cfg.PruneUploadsAfter
		panels := fp.cfg.Panels
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Call("filago:prune-tmp-uploads", func(ctx context.Context) error {
				for _, p := range panels {
					if pruner, ok := p.UploadStager().(schema.UploadPruner); ok {
						if _, err := pruner.PruneExpired(ctx, maxAge); err != nil {
							return err
						}
					}
				}
				return nil
			}).Hourly()
		})
	}

	return nil
}
