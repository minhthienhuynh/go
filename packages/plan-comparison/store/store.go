package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"plancomparison/models"
)

// ErrNoSnapshot is returned by RestoreLatestSnapshot when no snapshot row exists.
var ErrNoSnapshot = errors.New("store: no plan snapshot available")

const maxSnapshotCount = 3

// EnsureSeeded idempotently inserts or updates the default OpenCode Go provider and plans.
func EnsureSeeded(ctx context.Context, now time.Time) error {
	now = normalizeNow(now)

	if err := upsertProviders(ctx, []models.Provider{models.DefaultProvider()}, now); err != nil {
		return err
	}

	return upsertPlans(ctx, models.DefaultPlans(), now)
}

// HasEstimates reports whether at least one estimate row exists for planID.
func HasEstimates(ctx context.Context, planID string) (bool, error) {
	exists, err := model.Query[models.PlanModelEstimate]().
		WhereEq("plan_id", planID).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("store: check estimates for %q: %w", planID, err)
	}
	return exists, nil
}

// LoadDatabase reads all providers, plans, models, pricing, estimates, and the newest snapshot.
func LoadDatabase(ctx context.Context) (models.DatabasePayload, *models.PlanSnapshot, error) {
	payload, err := loadPayload(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	snap, err := loadLatestSnapshot(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	return payload, snap, nil
}

// SaveSyncedDatabase persists synced models, pricing, and estimates, prunes orphaned models,
// records a versioned snapshot, and retains only the 3 newest snapshots.
func SaveSyncedDatabase(
	ctx context.Context,
	payload models.DatabasePayload,
	fetchedAt time.Time,
	rolledBack bool,
) (models.PlanSnapshot, error) {
	fetchedAt = normalizeNow(fetchedAt)

	if err := upsertProviders(ctx, payload.Providers, fetchedAt); err != nil {
		return models.PlanSnapshot{}, err
	}
	if err := upsertPlans(ctx, payload.Plans, fetchedAt); err != nil {
		return models.PlanSnapshot{}, err
	}

	if err := applySyncedEntities(ctx, payload, fetchedAt); err != nil {
		return models.PlanSnapshot{}, err
	}

	latestVersion, err := model.Query[models.PlanSnapshot]().Max[*int64](ctx, "version")
	if err != nil {
		return models.PlanSnapshot{}, fmt.Errorf("store: query max snapshot version: %w", err)
	}
	version := int64(1)
	if latestVersion != nil {
		version = *latestVersion + 1
	}

	normalized := payload.Normalized()
	snap := models.PlanSnapshot{
		Version:    version,
		FetchedAt:  fetchedAt,
		RolledBack: rolledBack,
		ModelCount: int64(len(normalized.Models)),
		Payload:    db.NewJSON(normalized),
		CreatedAt:  fetchedAt,
	}
	if err := model.Create(ctx, &snap); err != nil {
		return models.PlanSnapshot{}, fmt.Errorf("store: insert plan snapshot: %w", err)
	}

	if err := pruneOldSnapshots(ctx, maxSnapshotCount); err != nil {
		return models.PlanSnapshot{}, err
	}

	return snap, nil
}

// RestoreLatestSnapshot repopulates models, pricing, and estimates from the newest snapshot
// and marks that snapshot as rolled_back.
func RestoreLatestSnapshot(
	ctx context.Context,
	now time.Time,
) (models.DatabasePayload, *models.PlanSnapshot, error) {
	now = normalizeNow(now)

	snap, err := loadLatestSnapshot(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}
	if snap == nil {
		return models.DatabasePayload{}, nil, ErrNoSnapshot
	}

	if err := ensureRequiredSeedRows(ctx, snap.Payload.V, now); err != nil {
		return models.DatabasePayload{}, nil, err
	}
	if err := applySyncedEntities(ctx, snap.Payload.V, now); err != nil {
		return models.DatabasePayload{}, nil, err
	}

	if _, err := model.Query[models.PlanSnapshot]().
		WhereEq("id", snap.ID).
		Update(ctx, db.Values{"rolled_back": true}); err != nil {
		return models.DatabasePayload{}, nil, fmt.Errorf("store: mark snapshot rolled back: %w", err)
	}
	snap.RolledBack = true

	loaded, err := loadPayload(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	return loaded, snap, nil
}

func normalizeNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}

func upsertProviders(ctx context.Context, providers []models.Provider, now time.Time) error {
	if len(providers) == 0 {
		return nil
	}

	rows := make([]models.Provider, len(providers))
	copy(rows, providers)
	for i := range rows {
		rows[i].CreatedAt = &now
		rows[i].UpdatedAt = &now
	}

	if _, err := model.Upsert(ctx, rows, []string{"id"}); err != nil {
		return fmt.Errorf("store: upsert providers: %w", err)
	}
	return nil
}

func upsertPlans(ctx context.Context, plans []models.Plan, now time.Time) error {
	if len(plans) == 0 {
		return nil
	}

	rows := make([]models.Plan, len(plans))
	copy(rows, plans)
	for i := range rows {
		rows[i].CreatedAt = &now
		rows[i].UpdatedAt = &now
	}

	if _, err := model.Upsert(ctx, rows, []string{"id"}); err != nil {
		return fmt.Errorf("store: upsert plans: %w", err)
	}
	return nil
}

func upsertModels(ctx context.Context, aiModels []models.AIModel, now time.Time) error {
	if len(aiModels) == 0 {
		return nil
	}

	rows := make([]models.AIModel, len(aiModels))
	copy(rows, aiModels)
	for i := range rows {
		rows[i].CreatedAt = &now
		rows[i].UpdatedAt = &now
	}

	if _, err := model.Upsert(ctx, rows, []string{"id"}); err != nil {
		return fmt.Errorf("store: upsert models: %w", err)
	}
	return nil
}

func ensureRequiredSeedRows(ctx context.Context, payload models.DatabasePayload, now time.Time) error {
	if err := upsertProviders(ctx, payload.Providers, now); err != nil {
		return err
	}
	if err := upsertPlans(ctx, payload.Plans, now); err != nil {
		return err
	}

	defaultProvider := models.DefaultProvider()

	hasProvider, err := model.Query[models.Provider]().WhereEq("id", defaultProvider.ID).Exists(ctx)
	if err != nil {
		return fmt.Errorf("store: check default provider: %w", err)
	}
	if !hasProvider {
		if err := upsertProviders(ctx, []models.Provider{defaultProvider}, now); err != nil {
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

func applySyncedEntities(ctx context.Context, payload models.DatabasePayload, now time.Time) error {
	// Delete old pricing and estimates for synced providers/plans before pruning
	// unreferenced slug-conflicting or orphaned models so FK constraints never trip.
	providerIDs := collectProviderIDs(payload)
	if len(providerIDs) > 0 {
		if _, err := model.Query[models.ModelPricing]().
			WhereIn("provider_id", providerIDs).
			Delete(ctx); err != nil {
			return fmt.Errorf("store: clear model pricing: %w", err)
		}
	}

	planIDs := collectPlanIDs(payload)
	if len(planIDs) > 0 {
		if _, err := model.Query[models.PlanModelEstimate]().
			WhereIn("plan_id", planIDs).
			Delete(ctx); err != nil {
			return fmt.Errorf("store: clear plan model estimates: %w", err)
		}
	}

	for _, m := range payload.Models {
		if err := clearStaleSlug(ctx, m); err != nil {
			return err
		}
	}

	if err := upsertModels(ctx, payload.Models, now); err != nil {
		return err
	}

	if len(payload.Pricing) > 0 {
		rows := make([]models.ModelPricing, len(payload.Pricing))
		copy(rows, payload.Pricing)
		for i := range rows {
			rows[i].CreatedAt = &now
			rows[i].UpdatedAt = &now
		}
		if err := model.InsertMany(ctx, rows); err != nil {
			return fmt.Errorf("store: insert model pricing: %w", err)
		}
	}

	if len(payload.PlanModels) > 0 {
		rows := make([]models.PlanModelEstimate, len(payload.PlanModels))
		copy(rows, payload.PlanModels)
		for i := range rows {
			rows[i].CreatedAt = &now
			rows[i].UpdatedAt = &now
		}
		if err := model.InsertMany(ctx, rows); err != nil {
			return fmt.Errorf("store: insert plan model estimates: %w", err)
		}
	}

	if _, err := model.Query[models.AIModel]().
		WhereNotIn("id", db.Table("plan_model_estimates").Select("model_id")).
		WhereNotIn("id", db.Table("model_pricing").Select("model_id")).
		Delete(ctx); err != nil {
		return fmt.Errorf("store: prune orphaned models: %w", err)
	}

	return nil
}

func clearStaleSlug(ctx context.Context, m models.AIModel) error {
	if _, err := model.Query[models.AIModel]().
		WhereEq("slug", m.Slug).
		WhereNe("id", m.ID).
		WhereNotIn("id", db.Table("plan_model_estimates").Select("model_id")).
		WhereNotIn("id", db.Table("model_pricing").Select("model_id")).
		Delete(ctx); err != nil {
		return fmt.Errorf("store: clear stale slug %q: %w", m.Slug, err)
	}
	return nil
}

func collectProviderIDs(payload models.DatabasePayload) []string {
	seen := make(map[string]struct{})
	for _, p := range payload.Providers {
		if p.ID != "" {
			seen[p.ID] = struct{}{}
		}
	}
	for _, pr := range payload.Pricing {
		if pr.ProviderID != "" {
			seen[pr.ProviderID] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return []string{models.DefaultProvider().ID}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func collectPlanIDs(payload models.DatabasePayload) []string {
	seen := make(map[string]struct{})
	for _, pl := range payload.Plans {
		if pl.ID != "" {
			seen[pl.ID] = struct{}{}
		}
	}
	for _, pm := range payload.PlanModels {
		if pm.PlanID != "" {
			seen[pm.PlanID] = struct{}{}
		}
	}
	if len(seen) == 0 {
		defaults := models.DefaultPlans()
		ids := make([]string, len(defaults))
		for i, pl := range defaults {
			ids[i] = pl.ID
		}
		return ids
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func pruneOldSnapshots(ctx context.Context, keep int) error {
	snaps, err := model.Query[models.PlanSnapshot]().
		OrderByDesc("version").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("store: list snapshots for pruning: %w", err)
	}
	if len(snaps) <= keep {
		return nil
	}

	ids := make([]int64, 0, len(snaps)-keep)
	for _, snap := range snaps[keep:] {
		ids = append(ids, snap.ID)
	}

	if _, err := model.Query[models.PlanSnapshot]().
		WhereIn("id", ids).
		Delete(ctx); err != nil {
		return fmt.Errorf("store: delete pruned snapshots: %w", err)
	}
	return nil
}

func loadPayload(ctx context.Context) (models.DatabasePayload, error) {
	providers, err := model.Query[models.Provider]().OrderBy("id").Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load providers: %w", err)
	}

	plans, err := model.Query[models.Plan]().OrderBy("id").Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load plans: %w", err)
	}

	aiModels, err := model.Query[models.AIModel]().OrderBy("id").Get(ctx)
	if err != nil {
		return models.DatabasePayload{}, fmt.Errorf("store: load models: %w", err)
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

func loadLatestSnapshot(ctx context.Context) (*models.PlanSnapshot, error) {
	snap, err := model.Query[models.PlanSnapshot]().
		OrderByDesc("version").
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: load latest snapshot: %w", err)
	}

	snap.Payload = db.NewJSON(snap.Payload.V.Normalized())
	return &snap, nil
}
