package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createModelPricingTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_comparison_model_pricing", func(table *schema.Blueprint) {
		table.ID()
		table.String("provider_id").Length(64).References("plan_comparison_providers").CascadeOnDelete()
		table.String("model_id").Length(191).References("plan_comparison_models").CascadeOnDelete()
		table.String("tier").Length(32)
		table.String("peak_schedule").Length(128).Nullable()
		table.JSON("peak_windows").Nullable()
		table.Double("input")
		table.Double("output")
		table.Double("cache_read")
		table.Double("cache_write").Nullable()
		table.Timestamps()

		table.Unique("provider_id", "model_id", "tier")
	})
}
