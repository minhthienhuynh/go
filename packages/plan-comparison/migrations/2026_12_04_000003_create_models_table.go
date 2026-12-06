package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createModelsTable(ctx context.Context) error {
	return schema.Create(ctx, "models", func(table *schema.Blueprint) {
		table.String("id").Length(191).Primary()
		table.String("slug").Length(191).Unique()
		table.String("name").Length(191)
		table.String("vendor").Length(128).Nullable()
		table.String("family").Length(128).Nullable()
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
