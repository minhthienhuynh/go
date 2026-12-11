package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addBoostColumnsToPlanModelEstimates(ctx context.Context) error {
	return schema.Alter(ctx, "plan_comparison_plan_model_estimates", func(table *schema.Blueprint) {
		table.Double("boost_multiple").Nullable()
		table.Double("base_est_per_month").Nullable()
	})
}
