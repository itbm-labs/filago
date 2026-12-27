// Package commands provides Official Laravel Go CLI generators and maintenance
// commands for Filago (`make:filago-*` and `filago:prune-tmp-uploads`).
package commands

import (
	laravel "go.laravel.com"

	"github.com/itbm-labs/filago/schema"
)

// All returns all Filago CLI commands ready to pass into laravel.Options.Commands
// or filago.Package(panel).WithCommands(commands.All()...). The stagers are those whose
// abandoned uploads filago:prune-tmp-uploads deletes.
func All(stagers ...schema.TempUploadStager) []laravel.Command {
	list := make([]laravel.Command, 0, len(generators)+1)
	for _, g := range generators {
		list = append(list, &makeCommand{generator: g})
	}
	return append(list, &PruneTmpUploadsCommand{Stagers: stagers})
}
