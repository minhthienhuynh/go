package service

import (
	"context"
	"errors"

	"plancomparison/models"
)

// LoadPageData loads the persisted dataset and, when autoSyncOnEmpty is true and no
// estimates exist for any default plan yet, synchronizes once under the lock.
func (s *Service) LoadPageData(ctx context.Context, autoSyncOnEmpty bool) (models.SyncResult, error) {
	if s == nil {
		return models.SyncResult{}, errors.New("service: nil Service")
	}

	if autoSyncOnEmpty {
		hasAny, err := s.hasAnyDefaultPlanEstimates(ctx)
		if err != nil {
			return models.SyncResult{}, err
		}
		if !hasAny {
			return s.syncWithOptions(ctx, true)
		}
	}

	payload, snap, err := s.loader.LoadDatabase(ctx)
	if err != nil {
		return models.SyncResult{}, err
	}
	return buildSyncResult(payload, snap, nil), nil
}
func (s *Service) hasAnyDefaultPlanEstimates(ctx context.Context) (bool, error) {
	for _, plan := range models.DefaultPlans() {
		hasEst, err := s.loader.HasEstimates(ctx, plan.ID)
		if err != nil {
			return false, err
		}
		if hasEst {
			return true, nil
		}
	}
	return false, nil
}
