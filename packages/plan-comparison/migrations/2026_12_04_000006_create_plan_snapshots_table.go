package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlanSnapshotsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_comparison_plan_snapshots", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("version")
		table.Timestamp("fetched_at")
		table.Boolean("rolled_back").Default(false)
		table.Integer("model_count")
		table.LongText("payload")
		table.Timestamp("created_at")
		table.Unique("version")
	})
}
