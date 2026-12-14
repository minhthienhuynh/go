package service

import (
	"context"
	"time"

	"go.laravel.com/date"

	"plancomparison/models"
)

const (
	syncLockKey = "plancomparison:sync"
	// syncBudget bounds a whole sync run (all fetches included); the lock TTL
	// stays comfortably above it so a slow run never loses mutual exclusion.
	syncBudget  = 90 * time.Second
	syncLockTTL = 3 * time.Minute
)

// Dependencies configures a Service instance.
type Dependencies struct {
	Locker      Locker
	Clock       func(context.Context) time.Time
	Store       PayloadStore
	Snapshots   SnapshotManager
	Loader      DatabaseLoader
	Providers   []ProviderSource
	NewEnricher func(ctx context.Context) Enricher
}

// Service coordinates crawling, persistence, locking, and snapshot rollback.
type Service struct {
	locker      Locker
	clock       func(context.Context) time.Time
	store       PayloadStore
	snapshots   SnapshotManager
	loader      DatabaseLoader
	providers   []ProviderSource
	newEnricher func(ctx context.Context) Enricher
}

// New constructs a Service with defaults for optional dependencies.
// Providers must be wired explicitly by the composition root.
func New(deps Dependencies) *Service {
	clock := deps.Clock
	if clock == nil {
		clock = func(ctx context.Context) time.Time { return date.Now(ctx) }
	}
	s := &Service{
		locker:      deps.Locker,
		clock:       clock,
		store:       deps.Store,
		snapshots:   deps.Snapshots,
		loader:      deps.Loader,
		providers:   deps.Providers,
		newEnricher: deps.NewEnricher,
	}
	if s.store == nil || s.snapshots == nil || s.loader == nil {
		panic("service: Store, Snapshots, and Loader dependencies are required")
	}
	if len(s.providers) == 0 {
		panic("service: Providers dependency is required")
	}
	if s.newEnricher == nil {
		s.newEnricher = func(context.Context) Enricher { return noopEnricher{} }
	}
	return s
}

func (s *Service) now(ctx context.Context) time.Time {
	t := s.clock(ctx)
	if t.IsZero() {
		return date.Now(ctx).UTC()
	}
	return t.UTC()
}

type noopEnricher struct{}

func (noopEnricher) Enrich(data models.ProviderSyncData) models.ProviderSyncData { return data }
