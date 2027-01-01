package plancomparison

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/schedule"
)

// SyncCommand synchronizes OpenCode Go, Command Code Go/GOAT, OpenDesign Go, OpenKodo Lite, Token Harbor Agent Pass, RouterPlus Pass, and Vercel Token Pass pricing and request estimates from upstream sources.
type SyncCommand struct {
	pkg *Package
}

// Name returns the console command name.
func (*SyncCommand) Name() string {
	return "plancomparison:sync"
}

// Description returns the console command description shown by `laravel list`.
func (*SyncCommand) Description() string {
	return "Sync OpenCode Go, Command Code Go/GOAT, OpenDesign Go, OpenKodo Lite, Token Harbor Agent Pass, RouterPlus Pass, and Vercel Token Pass model pricing and request estimates"
}

// Run executes the sync workflow and prints a summary to the console.
func (cmd *SyncCommand) Run(ctx context.Context, c *console.Console) error {
	res, err := cmd.pkg.serviceFor().Sync(ctx)
	if err != nil {
		return err
	}

	if res.RolledBack {
		c.Warnf("Rolled back to snapshot (%d models, fetched at %s).", len(res.Database.Models), res.FetchedAt)
		return nil
	}
	if res.SyncError != nil {
		c.Warnf("Sync warning: %s", *res.SyncError)
	}

	c.Successf("Synced %d models and %d plan estimates (fetched at %s).", len(res.Database.Models), len(res.Database.PlanModels), res.FetchedAt)
	return nil
}

func registerSchedule(app *laravel.Registrar, pkg *Package) {
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Call("plancomparison:sync", func(ctx context.Context) error {
			_, err := pkg.serviceFor().Sync(ctx)
			return err
		}).Daily()
	})
}
