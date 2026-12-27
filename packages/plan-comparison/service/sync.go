package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"plancomparison/models"
)

// Sync fetches upstream model and pricing data sequentially per provider under
// a distributed lock, enriches via AA/models.dev, persists per provider, applies
// variant base fallbacks, and records one end-of-run snapshot.
func (s *Service) Sync(ctx context.Context) (models.SyncResult, error) {
	return s.syncWithOptions(ctx, false)
}
func (s *Service) syncWithOptions(ctx context.Context, onlyIfEmpty bool) (models.SyncResult, error) {
	if s == nil || s.locker == nil {
		return models.SyncResult{}, errors.New("service: locker dependency is required")
	}

	var result models.SyncResult
	syncCtx, cancel := context.WithTimeout(ctx, syncBudget)
	defer cancel()
	err := s.locker.WithLock(syncCtx, syncLockKey, syncLockTTL, func(lockCtx context.Context) error {
		if onlyIfEmpty {
			hasAny, err := s.hasAnyDefaultPlanEstimates(lockCtx)
			if err != nil {
				return err
			}
			if hasAny {
				payload, snap, err := s.loader.LoadDatabase(lockCtx)
				if err != nil {
					return err
				}
				result = buildSyncResult(payload, snap, nil)
				return nil
			}
		}

		now := s.now(lockCtx)

		enricher := s.newEnricher(lockCtx)

		var (
			providerErrs []error
			successCount int
			gaps         []models.ModelMapGap
			seenGaps     = make(map[models.ModelMapGap]struct{})
		)
		recordGaps := func(items []models.ModelMapGap) {
			for _, gap := range items {
				if _, ok := seenGaps[gap]; ok {
					continue
				}
				seenGaps[gap] = struct{}{}
				gaps = append(gaps, gap)
			}
		}
		for _, src := range s.providers {
			data, stepErr := src.Build(lockCtx, now)
			if stepErr != nil {
				providerErrs = append(providerErrs, fmt.Errorf("%s: %w", src.ID(), stepErr))
				continue
			}
			recordGaps(data.MappingGaps)
			data = enricher.Enrich(data)
			if guardErr := guardAgainstCatalogCollapse(lockCtx, s.store, src.ID(), data); guardErr != nil {
				providerErrs = append(providerErrs, guardErr)
				continue
			}
			if saveErr := s.store.SaveProviderPayload(lockCtx, data.DatabasePayload(), src.Authoritative(), now); saveErr != nil {
				providerErrs = append(providerErrs, fmt.Errorf("%s: %w", src.ID(), saveErr))
				continue
			}
			successCount++
		}

		if successCount == 0 {
			joinedErr := errors.Join(providerErrs...)
			var fallbackErr error
			result, fallbackErr = s.handleCrawlFailure(lockCtx, now, joinedErr)
			result.MappingGaps = gaps
			return fallbackErr
		}

		loaded, loadedSnap, txErr := s.snapshots.FinalizeSync(lockCtx, now)
		if txErr != nil {
			// Providers already committed; surface their data with a warning
			// instead of discarding the whole sync result.
			payload, snap, loadErr := s.loader.LoadDatabase(lockCtx)
			if loadErr != nil {
				return txErr
			}
			msg := errors.Join(append(providerErrs, fmt.Errorf("record snapshot: %w", txErr))...).Error()
			result = buildSyncResult(payload, snap, &msg)
			result.MappingGaps = gaps
			return nil
		}

		var syncErr *string
		if len(providerErrs) > 0 {
			msg := errors.Join(providerErrs...).Error()
			syncErr = &msg
		}
		result = buildSyncResult(loaded, loadedSnap, syncErr)
		result.MappingGaps = gaps
		return nil
	})
	if err != nil {
		// Another sync is already running: serve the saved data with a warning
		// instead of failing the request (cold-start visitors included).
		if errors.Is(err, ErrLockTimeout) {
			if payload, snap, loadErr := s.loader.LoadDatabase(ctx); loadErr == nil {
				msg := "sync already in progress; showing saved data"
				return buildSyncResult(payload, snap, &msg), nil
			}
		}
		return result, err
	}
	return result, nil
}

// guardAgainstCatalogCollapse rejects a provider payload whose estimate count
// collapsed versus what is already stored (a degraded upstream parse), so a
// bad crawl cannot wipe a healthy catalog.
func guardAgainstCatalogCollapse(ctx context.Context, store PayloadStore, providerID string, data models.ProviderSyncData) error {
	incomingByPlan := make(map[string]int, len(data.Plans))
	for _, pm := range data.PlanModels {
		incomingByPlan[pm.PlanID]++
	}
	for _, plan := range data.Plans {
		existing, err := store.CountPlanEstimates(ctx, []string{plan.ID})
		if err != nil {
			return fmt.Errorf("%s: %w", providerID, err)
		}
		incoming := incomingByPlan[plan.ID]
		if existing > 0 && (incoming == 0 || incoming*2 <= existing) {
			return fmt.Errorf("%s: estimate count dropped from %d to %d for plan %s; keeping existing data",
				providerID, existing, incoming, plan.ID)
		}
	}
	return nil
}
func (s *Service) handleCrawlFailure(
	ctx context.Context,
	now time.Time,
	crawlErr error,
) (models.SyncResult, error) {
	hasEst, err := s.hasAnyDefaultPlanEstimates(ctx)
	if err != nil {
		return models.SyncResult{}, fmt.Errorf("service: check existing estimates after %v: %w", crawlErr, err)
	}
	if hasEst {
		payload, snap, loadErr := s.loader.LoadDatabase(ctx)
		if loadErr != nil {
			return models.SyncResult{}, fmt.Errorf("service: load existing database after %v: %w", crawlErr, loadErr)
		}
		errMsg := crawlErr.Error()
		return buildSyncResult(payload, snap, &errMsg), crawlErr
	}

	restored, snap, restoreErr := s.snapshots.RestoreLatestSnapshot(ctx, now)
	if restoreErr == nil {
		res := buildSyncResult(restored, snap, nil)
		res.RolledBack = true
		return res, nil
	}
	if errors.Is(restoreErr, models.ErrNoSnapshot) {
		return models.SyncResult{}, crawlErr
	}
	return models.SyncResult{}, fmt.Errorf("service: restore latest snapshot after %v: %w", crawlErr, restoreErr)
}
