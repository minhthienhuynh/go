package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/date"

	"plancomparison/store"
)

// All lists every seeder shipped by the plan-comparison package.
var All = []laravel.Seeder{
	{Name: "plancomparison:plans", Run: Run},
}

// Run idempotently seeds default provider and subscription plan rows.
func Run(ctx context.Context) error {
	return store.Store{}.EnsureSeeded(ctx, date.Now(ctx))
}
