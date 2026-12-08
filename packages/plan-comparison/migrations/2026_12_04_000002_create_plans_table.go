package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlansTable(ctx context.Context) error {
	return schema.Create(ctx, "plans", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("provider_id").Length(64).References("providers").CascadeOnDelete()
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
		table.Integer("weekly_window_days").Nullable()
		table.Timestamps()
	})
}
