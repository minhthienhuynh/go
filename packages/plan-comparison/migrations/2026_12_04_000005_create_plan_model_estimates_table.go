package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlanModelEstimatesTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_comparison_plan_model_estimates", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan_id").Length(64).References("plan_comparison_plans").CascadeOnDelete()
		table.String("model_id").Length(191).References("plan_comparison_models").CascadeOnDelete()
		table.Double("monthly_credits_usd")
		table.Double("est_per_5h").Nullable()
		table.Double("est_per_week").Nullable()
		table.Double("est_per_month").Nullable()
		table.String("source_url").Length(512).Nullable()
		table.Timestamp("fetched_at").Nullable()
		table.Timestamps()

		table.Unique("plan_id", "model_id")
	})
}
