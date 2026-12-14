package store

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/model"

	"plancomparison/models"
)

// EnsureSeeded idempotently inserts or updates the default providers and plans.
func (s Store) EnsureSeeded(ctx context.Context, now time.Time) error {
	now = normalizeNow(ctx, now)

	return ensureRequiredSeedRows(ctx, models.DatabasePayload{
		Providers: models.DefaultProviders(),
		Plans:     models.DefaultPlans(),
	}, now)
}
func ensureRequiredSeedRows(ctx context.Context, payload models.DatabasePayload, now time.Time) error {
	if err := upsertProviders(ctx, payload.Providers, now); err != nil {
		return err
	}
	if err := upsertPlans(ctx, payload.Plans, now); err != nil {
		return err
	}

	var missingProviders []models.Provider
	for _, defaultProvider := range models.DefaultProviders() {
		hasProvider, err := model.Query[models.Provider]().WhereEq("id", defaultProvider.ID).Exists(ctx)
		if err != nil {
			return fmt.Errorf("store: check default provider %q: %w", defaultProvider.ID, err)
		}
		if !hasProvider {
			missingProviders = append(missingProviders, defaultProvider)
		}
	}
	if len(missingProviders) > 0 {
		if err := upsertProviders(ctx, missingProviders, now); err != nil {
			return err
		}
	}

	var missingPlans []models.Plan
	for _, defaultPlan := range models.DefaultPlans() {
		hasPlan, err := model.Query[models.Plan]().WhereEq("id", defaultPlan.ID).Exists(ctx)
		if err != nil {
			return fmt.Errorf("store: check default plan %q: %w", defaultPlan.ID, err)
		}
		if !hasPlan {
			missingPlans = append(missingPlans, defaultPlan)
		}
	}
	if len(missingPlans) > 0 {
		if err := upsertPlans(ctx, missingPlans, now); err != nil {
			return err
		}
	}

	return nil
}
