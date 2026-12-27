package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"

	"github.com/itbm-labs/filago/schema"
)

// PruneTmpUploadsCommand deletes abandoned temporary uploads in filago-tmp/ older than --older-than.
type PruneTmpUploadsCommand struct {
	Stagers   []schema.TempUploadStager
	olderThan time.Duration
}

func (*PruneTmpUploadsCommand) Name() string { return "filago:prune-tmp-uploads" }
func (*PruneTmpUploadsCommand) Description() string {
	return "Delete the uploads in filago-tmp/ that no form saved"
}

func (cmd *PruneTmpUploadsCommand) Flags(fs *flag.FlagSet) {
	fs.DurationVar(&cmd.olderThan, "older-than", 24*time.Hour, "Delete staged uploads older than this duration")
}

func (cmd *PruneTmpUploadsCommand) Run(ctx context.Context, c *console.Console) error {
	totalPruned := 0
	for _, stager := range cmd.Stagers {
		pruner, ok := stager.(schema.UploadPruner)
		if !ok {
			continue
		}
		n, err := pruner.PruneExpired(ctx, cmd.olderThan)
		if err != nil {
			return err
		}
		totalPruned += n
	}

	c.Successf("Pruned %d abandoned temporary upload(s).", totalPruned)
	return nil
}
