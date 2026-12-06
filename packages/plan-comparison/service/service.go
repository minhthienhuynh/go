package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"

	"plancomparison/crawl"
	"plancomparison/models"
	"plancomparison/store"
)

const (
	syncLockKey = "plancomparison:sync"
	syncLockTTL = 2 * time.Minute
)

func hasAllDefaultPlanEstimates(ctx context.Context) (bool, error) {
	return checkDefaultPlanEstimates(ctx, true)
}

func hasAnyDefaultPlanEstimates(ctx context.Context) (bool, error) {
	return checkDefaultPlanEstimates(ctx, false)
}

func checkDefaultPlanEstimates(ctx context.Context, requireAll bool) (bool, error) {
	for _, plan := range models.DefaultPlans() {
		hasEst, err := store.HasEstimates(ctx, plan.ID)
		if err != nil {
			return false, err
		}
		if hasEst && !requireAll {
			return true, nil
		}
		if !hasEst && requireAll {
			return false, nil
		}
	}
	return requireAll, nil
}

// Locker serializes concurrent sync executions across workers or requests.
type Locker interface {
	WithLock(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) error) error
}

// Dependencies configures a Service instance.
type Dependencies struct {
	Locker Locker
	Fetch  crawl.FetchFunc
	Clock  func(context.Context) time.Time
}

// Service coordinates crawling, persistence, locking, and snapshot rollback.
type Service struct {
	locker Locker
	fetch  crawl.FetchFunc
	clock  func(context.Context) time.Time
}

// New constructs a Service with defaults for optional dependencies.
func New(deps Dependencies) *Service {
	clock := deps.Clock
	if clock == nil {
		clock = func(context.Context) time.Time { return time.Now().UTC() }
	}
	return &Service{
		locker: deps.Locker,
		fetch:  deps.Fetch,
		clock:  clock,
	}
}

// LoadPageData loads the persisted dataset and, when autoSyncOnEmpty is true and no
// estimates exist for the OpenCode Go plan yet, synchronizes once under the lock.
func (s *Service) LoadPageData(ctx context.Context, autoSyncOnEmpty bool) (models.SyncResult, error) {
	if s == nil {
		return models.SyncResult{}, errors.New("service: nil Service")
	}

	if autoSyncOnEmpty {
		hasAll, err := hasAllDefaultPlanEstimates(ctx)
		if err != nil {
			return models.SyncResult{}, err
		}
		if !hasAll {
			return s.syncWithOptions(ctx, true)
		}
	}

	payload, snap, err := store.LoadDatabase(ctx)
	if err != nil {
		return models.SyncResult{}, err
	}
	return buildSyncResult(payload, snap, nil), nil
}

// Sync fetches upstream model and pricing data under a distributed lock, persists it
// transactionally, and falls back to existing rows or the latest snapshot on failure.
func (s *Service) Sync(ctx context.Context) (models.SyncResult, error) {
	return s.syncWithOptions(ctx, false)
}

func (s *Service) syncWithOptions(ctx context.Context, onlyIfEmpty bool) (models.SyncResult, error) {
	if s == nil || s.locker == nil {
		return models.SyncResult{}, errors.New("service: locker dependency is required")
	}

	var result models.SyncResult
	err := s.locker.WithLock(ctx, syncLockKey, syncLockTTL, func(lockCtx context.Context) error {
		if onlyIfEmpty {
			hasAll, err := hasAllDefaultPlanEstimates(lockCtx)
			if err != nil {
				return err
			}
			if hasAll {
				payload, snap, err := store.LoadDatabase(lockCtx)
				if err != nil {
					return err
				}
				result = buildSyncResult(payload, snap, nil)
				return nil
			}
		}

		now := s.now(lockCtx)

		payload, crawlErr := s.fetchAndBuild(lockCtx, now)
		if crawlErr != nil {
			var fallbackErr error
			result, fallbackErr = s.handleCrawlFailure(lockCtx, now, crawlErr)
			return fallbackErr
		}

		var (
			loaded     models.DatabasePayload
			loadedSnap *models.PlanSnapshot
			savedSnap  models.PlanSnapshot
		)
		if txErr := db.Transaction(lockCtx, func(txCtx context.Context) error {
			if err := store.EnsureSeeded(txCtx, now); err != nil {
				return err
			}
			var err error
			savedSnap, err = store.SaveSyncedDatabase(txCtx, payload, now, false)
			if err != nil {
				return err
			}
			loaded, loadedSnap, err = store.LoadDatabase(txCtx)
			return err
		}); txErr != nil {
			return txErr
		}

		if loadedSnap == nil {
			loadedSnap = &savedSnap
		}
		result = buildSyncResult(loaded, loadedSnap, nil)
		return nil
	})
	if err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) fetchAndBuild(ctx context.Context, now time.Time) (models.DatabasePayload, error) {
	sources, err := crawl.FetchSources(ctx, s.fetch)
	if err != nil {
		return models.DatabasePayload{}, err
	}
	return crawl.BuildOpenCodeDatabase(crawl.BuildInput{
		OpenCodeAPI:         sources.OpenCodeAPI,
		OpenCodeConsoleHTML: sources.OpenCodeConsoleHTML,
		AALeaderboardHTML:   sources.AALeaderboardHTML,
		ModelsDevJSON:       sources.ModelsDevJSON,
		FetchedAt:           now,
		SourceURL:           crawl.OpenCodeConsoleURL,
	})
}

func (s *Service) handleCrawlFailure(
	ctx context.Context,
	now time.Time,
	crawlErr error,
) (models.SyncResult, error) {
	hasEst, err := hasAnyDefaultPlanEstimates(ctx)
	if err != nil {
		return models.SyncResult{}, fmt.Errorf("service: check existing estimates after %v: %w", crawlErr, err)
	}
	if hasEst {
		payload, snap, loadErr := store.LoadDatabase(ctx)
		if loadErr != nil {
			return models.SyncResult{}, fmt.Errorf("service: load existing database after %v: %w", crawlErr, loadErr)
		}
		errMsg := crawlErr.Error()
		return buildSyncResult(payload, snap, &errMsg), crawlErr
	}

	var (
		restored models.DatabasePayload
		snap     *models.PlanSnapshot
	)
	restoreErr := db.Transaction(ctx, func(txCtx context.Context) error {
		var err error
		restored, snap, err = store.RestoreLatestSnapshot(txCtx, now)
		return err
	})
	if restoreErr == nil {
		res := buildSyncResult(restored, snap, nil)
		res.RolledBack = true
		return res, nil
	}
	if errors.Is(restoreErr, store.ErrNoSnapshot) {
		return models.SyncResult{}, crawlErr
	}
	return models.SyncResult{}, fmt.Errorf("service: restore latest snapshot after %v: %w", crawlErr, restoreErr)
}

func (s *Service) now(ctx context.Context) time.Time {
	t := s.clock(ctx)
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}

func buildSyncResult(payload models.DatabasePayload, snap *models.PlanSnapshot, syncErr *string) models.SyncResult {
	var (
		fetchedAt  string
		rolledBack bool
	)
	if snap != nil {
		if !snap.FetchedAt.IsZero() {
			fetchedAt = snap.FetchedAt.UTC().Format(time.RFC3339)
		}
		rolledBack = snap.RolledBack
	}
	return models.SyncResult{
		Database:   payload,
		FetchedAt:  fetchedAt,
		RolledBack: rolledBack,
		SyncError:  syncErr,
	}
}
