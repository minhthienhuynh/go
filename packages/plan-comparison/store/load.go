package store

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"plancomparison/models"
)

// HasEstimates reports whether at least one estimate row exists for planID.
func (s Store) HasEstimates(ctx context.Context, planID string) (bool, error) {
	exists, err := model.Query[models.PlanModelEstimate]().
		WhereEq("plan_id", planID).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("store: check estimates for %q: %w", planID, err)
	}
	return exists, nil
}

// CountPlanEstimates returns how many estimate rows exist for the given plans.
func (s Store) CountPlanEstimates(ctx context.Context, planIDs []string) (int, error) {
	if len(planIDs) == 0 {
		return 0, nil
	}
	count, err := model.Query[models.PlanModelEstimate]().
		WhereIn("plan_id", planIDs).
		Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("store: count estimates for plans %v: %w", planIDs, err)
	}
	return count, nil
}

// LoadDatabase reads all providers, plans, models, pricing, estimates, and the newest snapshot.
func (s Store) LoadDatabase(ctx context.Context) (models.DatabasePayload, *models.PlanSnapshot, error) {
	payload, err := s.loadPayload(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	snap, err := loadLatestSnapshot(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	return payload, snap, nil
}

// LoadModels reads all persisted AIModel rows ordered by ID.
func (s Store) LoadModels(ctx context.Context) ([]models.AIModel, error) {
	aiModels, err := model.Query[models.AIModel]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: load models: %w", err)
	}
	return aiModels, nil
}
func (s Store) loadPayload(ctx context.Context) (models.DatabasePayload, error) {
	providers, err := model.Query[models.Provider]().OrderBy("id").Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load providers: %w", err)
	}

	plans, err := model.Query[models.Plan]().OrderBy("id").Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load plans: %w", err)
	}

	aiModels, err := s.LoadModels(ctx)
	if err != nil {
		return models.DatabasePayload{}, err
	}

	pricing, err := model.Query[models.ModelPricing]().
		OrderBy("provider_id").
		OrderBy("model_id").
		OrderBy("tier").
		Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load model pricing: %w", err)
	}

	planModels, err := model.Query[models.PlanModelEstimate]().
		OrderBy("plan_id").
		OrderBy("model_id").
		Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load plan model estimates: %w", err)
	}

	return models.DatabasePayload{
		Providers:  providers,
		Plans:      plans,
		Models:     aiModels,
		Pricing:    pricing,
		PlanModels: planModels,
	}, nil
}
