package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createModelsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_comparison_models", func(table *schema.Blueprint) {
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
	})
}
