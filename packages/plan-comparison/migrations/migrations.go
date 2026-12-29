package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the single fresh-install migration shipped by the pre-merge package.
var All = []db.Migration{
	{Name: "2026_12_29_000001_create_plan_comparison_tables", Run: createPlanComparisonTables},
}

func createPlanComparisonTables(ctx context.Context) error {
	if err := schema.Create(ctx, "plan_comparison_providers", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("name").Length(128)
		table.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "plan_comparison_plans", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("provider_id").Length(64).References("plan_comparison_providers").CascadeOnDelete()
		table.String("name").Length(128)
		table.Double("monthly_price_usd")
		table.Double("monthly_credit_usd")
		table.Boolean("has_api_access")
		table.Double("limit_5h_usd").Nullable()
		table.Double("limit_weekly_usd").Nullable()
		table.Double("limit_monthly_usd")
		table.Double("limit_5h_percent").Nullable()
		table.Double("limit_weekly_percent").Nullable()
		table.Double("limit_monthly_percent").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "plan_comparison_models", func(table *schema.Blueprint) {
		table.String("id").Length(191).Primary()
		table.String("name").Length(191)
		table.String("slug").Length(191).Default("")
		table.BigInteger("context_window").Nullable()
		table.BigInteger("output_limit").Nullable()
		table.Boolean("supports_text").Default(true)
		table.Boolean("supports_vision").Default(false)
		table.Boolean("supports_reasoning").Default(false)
		table.Double("intelligence_index").Nullable()
		table.String("release_date").Length(10).Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "plan_comparison_model_pricing", func(table *schema.Blueprint) {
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
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "plan_comparison_plan_model_estimates", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan_id").Length(64).References("plan_comparison_plans").CascadeOnDelete()
		table.String("model_id").Length(191).References("plan_comparison_models").CascadeOnDelete()
		table.Double("monthly_credits_usd")
		table.Double("est_per_5h").Nullable()
		table.Double("est_per_week").Nullable()
		table.Double("est_per_month").Nullable()
		table.Double("boost_multiple").Nullable()
		table.Double("base_est_per_month").Nullable()
		table.String("source_url").Length(512).Nullable()
		table.Timestamp("fetched_at").Nullable()
		table.Timestamps()

		table.Unique("plan_id", "model_id")
	}); err != nil {
		return err
	}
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
