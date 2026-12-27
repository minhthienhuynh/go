package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProvidersTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_comparison_providers", func(table *schema.Blueprint) {
		table.String("id").Length(64).Primary()
		table.String("name").Length(128)
		table.Timestamps()
	})
}
