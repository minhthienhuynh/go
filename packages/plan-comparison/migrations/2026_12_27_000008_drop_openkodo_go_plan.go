package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"plancomparison/models"
)

func dropOpenKodoGoPlan(ctx context.Context) error {
	if _, err := model.Query[models.PlanModelEstimate]().WhereEq("plan_id", "ok-go").Delete(ctx); err != nil {
		return fmt.Errorf("migration: delete ok-go estimates: %w", err)
	}
	if _, err := model.Query[models.Plan]().WhereEq("id", "ok-go").Delete(ctx); err != nil {
		return fmt.Errorf("migration: delete ok-go plan: %w", err)
	}
	return nil
}
