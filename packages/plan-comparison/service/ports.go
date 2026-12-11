package service

import (
	"context"
	"errors"
	"time"

	"plancomparison/models"
)

// ErrLockTimeout is returned (wrapped) by Locker adapters when lock acquisition
// times out, so the core never imports the framework cache error type.
var ErrLockTimeout = errors.New("service: lock timeout")

// ProviderSource is one upstream provider adapter (OpenCode/Command Code/OpenKodo).
// Implementations must return a fully populated ProviderSyncData whose Provider
// and Plans match ID(), or an error (crawl.ErrEmptyCrawlResult on empty upstream).
type ProviderSource interface {
	ID() string
	Authoritative() bool
	Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error)
}

// PayloadStore persists one provider's payload atomically; the adapter owns the transaction.
type PayloadStore interface {
	SaveProviderPayload(ctx context.Context, payload models.DatabasePayload, authoritative bool, now time.Time) error
	CountPlanEstimates(ctx context.Context, planIDs []string) (int, error)
}

// SnapshotManager owns end-of-run finalization atomically (fallbacks + snapshot +
// reload) and rollback restore. RestoreLatestSnapshot returns
// models.ErrNoSnapshot when no snapshot exists.
type SnapshotManager interface {
	FinalizeSync(ctx context.Context, now time.Time) (models.DatabasePayload, *models.PlanSnapshot, error)
	RestoreLatestSnapshot(ctx context.Context, now time.Time) (models.DatabasePayload, *models.PlanSnapshot, error)
}

// DatabaseLoader serves page loads and seeding checks.
type DatabaseLoader interface {
	LoadDatabase(ctx context.Context) (models.DatabasePayload, *models.PlanSnapshot, error)
	HasEstimates(ctx context.Context, planID string) (bool, error)
	EnsureSeeded(ctx context.Context, now time.Time) error
}

// Enricher decorates one provider's payload with AA/models.dev metadata.
type Enricher interface {
	Enrich(data models.ProviderSyncData) models.ProviderSyncData
}

// Locker serializes concurrent sync executions across workers or requests.
type Locker interface {
	WithLock(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) error) error
}
