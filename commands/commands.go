// Package commands provides Official Laravel Go CLI generators and maintenance
// commands for Filago (`make:filago-*` and `filago:prune-tmp-uploads`).
package commands

import (
	laravel "go.laravel.com"

	"github.com/itbm-labs/filago/schema"
)

// All returns all Filago CLI commands ready to pass into laravel.Options.Commands
// or filago.Package(panel).WithCommands(commands.All()...).
func All(stagers ...schema.TempUploadStager) []laravel.Command {
	return []laravel.Command{
		&MakePanelCommand{},
		&MakeResourceCommand{},
		&MakePageCommand{},
		&MakeWidgetCommand{},
		&MakeRelationCommand{},
		&MakeClusterCommand{},
		&MakeExporterCommand{},
		&MakeImporterCommand{},
		&MakePluginCommand{},
		&MakeUserCommand{},
		&MakeThemeCommand{},
		&MakeFormCommand{},
		&MakeTableCommand{},
		&MakeInfolistCommand{},
		&PruneTmpUploadsCommand{Stagers: stagers},
	}
}
