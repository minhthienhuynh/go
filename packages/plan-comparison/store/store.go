package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"plancomparison/crawl"
	"plancomparison/models"
)

// ErrNoSnapshot is returned by RestoreLatestSnapshot when no snapshot row exists.
var ErrNoSnapshot = errors.New("store: no plan snapshot available")

const maxSnapshotCount = 3

// EnsureSeeded idempotently inserts or updates the default OpenCode Go provider and plans.
func EnsureSeeded(ctx context.Context, now time.Time) error {
	now = normalizeNow(now)

	if err := upsertProviders(ctx, models.DefaultProviders(), now); err != nil {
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

// CountPlanEstimates returns how many estimate rows exist for the given plans.
func CountPlanEstimates(ctx context.Context, planIDs []string) (int, error) {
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

// LoadModels reads all persisted AIModel rows ordered by ID.
func LoadModels(ctx context.Context) ([]models.AIModel, error) {
	aiModels, err := model.Query[models.AIModel]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: load models: %w", err)
	}
	return aiModels, nil
}

// SaveProviderPayload resolves incoming models strictly against existing DB models,
// merges metadata non-destructively (preserving richer fields when !authoritativeMetadata),
// replaces only that provider's pricing and plan estimates, and prunes orphaned models.
func SaveProviderPayload(
	ctx context.Context,
	payload models.DatabasePayload,
	authoritativeMetadata bool,
	now time.Time,
) error {
	now = normalizeNow(now)

	if err := ensureRequiredSeedRows(ctx, payload, now); err != nil {
		return err
	}

	dbModels, err := LoadModels(ctx)
	if err != nil {
		return err
	}

	resolved := resolveProviderPayload(payload, dbModels, authoritativeMetadata)
	return applySyncedEntities(ctx, resolved, now)
}

// ApplyBaseModelFallbacks copies missing IntelligenceIndex and ReleaseDate values
// onto variant models from sibling base models in the DB using BaseModelCandidates.
func ApplyBaseModelFallbacks(ctx context.Context, now time.Time) error {
	now = normalizeNow(now)

	dbModels, err := LoadModels(ctx)
	if err != nil {
		return err
	}
	byID := make(map[string]models.AIModel, len(dbModels))
	for _, m := range dbModels {
		byID[strings.ToLower(m.ID)] = m
	}

	var updates []models.AIModel
	for _, m := range dbModels {
		if m.IntelligenceIndex != nil && m.ReleaseDate != nil {
			continue
		}
		changed := false
		for _, candidate := range crawl.BaseModelCandidates(m.ID) {
			base, ok := byID[strings.ToLower(candidate)]
			if !ok {
				continue
			}
			if m.IntelligenceIndex == nil && base.IntelligenceIndex != nil {
				v := *base.IntelligenceIndex
				m.IntelligenceIndex = &v
				changed = true
			}
			if m.ReleaseDate == nil && base.ReleaseDate != nil {
				d := *base.ReleaseDate
				m.ReleaseDate = &d
				changed = true
			}
			if m.IntelligenceIndex != nil && m.ReleaseDate != nil {
				break
			}
		}
		if changed {
			updates = append(updates, m)
		}
	}

	return upsertModels(ctx, updates, now)
}

// RecordSnapshot writes one versioned PlanSnapshot capturing the current full database
// and retains at most 3 recent snapshots.
func RecordSnapshot(
	ctx context.Context,
	fetchedAt time.Time,
	rolledBack bool,
) (models.PlanSnapshot, error) {
	fetchedAt = normalizeNow(fetchedAt)

	payload, err := loadPayload(ctx)
	if err != nil {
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

// SaveSyncedDatabase persists synced models, pricing, and estimates, prunes orphaned models,
// records a versioned snapshot, and retains only the 3 newest snapshots.
//
// Deprecated: production sync uses per-provider SaveProviderPayload plus a
// single RecordSnapshot at the end of the run. This whole-payload variant is
// kept only for the store tests that exercise snapshot retention directly.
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

	return RecordSnapshot(ctx, fetchedAt, rolledBack)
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

func applySyncedEntities(ctx context.Context, payload models.DatabasePayload, now time.Time) error {
	// Delete old pricing and estimates for synced providers/plans before pruning
	// unreferenced orphaned models so FK constraints never trip.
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

	aiModels, err := LoadModels(ctx)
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

var idSepReplacer = strings.NewReplacer(".", "-", "_", "-")

func normID(id string) string {
	return idSepReplacer.Replace(strings.ToLower(strings.TrimSpace(id)))
}

func resolveProviderPayload(
	payload models.DatabasePayload,
	dbModels []models.AIModel,
	authoritative bool,
) models.DatabasePayload {
	remap := make(map[string]string, len(payload.Models))
	mergedIdx := make(map[string]int, len(payload.Models))
	resolvedModels := make([]models.AIModel, 0, len(payload.Models))

	for _, incoming := range payload.Models {
		var merged models.AIModel
		if matched, ok := resolveModelAgainstDB(incoming, dbModels); ok {
			merged = mergeModelMetadata(matched, incoming, authoritative)
		} else {
			merged = incoming
		}
		remap[incoming.ID] = merged.ID
		if idx, exists := mergedIdx[merged.ID]; exists {
			resolvedModels[idx] = mergeModelMetadata(resolvedModels[idx], merged, authoritative)
			continue
		}
		mergedIdx[merged.ID] = len(resolvedModels)
		resolvedModels = append(resolvedModels, merged)
	}

	seenPricing := make(map[string]struct{}, len(payload.Pricing))
	resolvedPricing := make([]models.ModelPricing, 0, len(payload.Pricing))
	for _, pr := range payload.Pricing {
		if targetID, ok := remap[pr.ModelID]; ok {
			pr.ModelID = targetID
		}
		key := pr.ProviderID + ":" + pr.ModelID + ":" + pr.Tier
		if _, dup := seenPricing[key]; dup {
			continue
		}
		seenPricing[key] = struct{}{}
		resolvedPricing = append(resolvedPricing, pr)
	}

	seenEstimates := make(map[string]struct{}, len(payload.PlanModels))
	resolvedEstimates := make([]models.PlanModelEstimate, 0, len(payload.PlanModels))
	for _, pm := range payload.PlanModels {
		if targetID, ok := remap[pm.ModelID]; ok {
			pm.ModelID = targetID
		}
		key := pm.PlanID + ":" + pm.ModelID
		if _, dup := seenEstimates[key]; dup {
			continue
		}
		seenEstimates[key] = struct{}{}
		resolvedEstimates = append(resolvedEstimates, pm)
	}

	return models.DatabasePayload{
		Providers:  payload.Providers,
		Plans:      payload.Plans,
		Models:     resolvedModels,
		Pricing:    resolvedPricing,
		PlanModels: resolvedEstimates,
	}
}

func resolveModelAgainstDB(incoming models.AIModel, dbModels []models.AIModel) (models.AIModel, bool) {
	for _, dbm := range dbModels {
		if strings.EqualFold(dbm.ID, incoming.ID) {
			return dbm, true
		}
	}

	targetNorm := normID(incoming.ID)
	if targetNorm != "" {
		var found models.AIModel
		matches := 0
		for _, dbm := range dbModels {
			if normID(dbm.ID) == targetNorm {
				found = dbm
				matches++
			}
		}
		if matches == 1 {
			return found, true
		}
	}

	targetName := crawl.MatchName(incoming.Name)
	if targetName != "" {
		var found models.AIModel
		matches := 0
		for _, dbm := range dbModels {
			if crawl.MatchName(dbm.Name) == targetName {
				found = dbm
				matches++
			}
		}
		if matches == 1 {
			return found, true
		}
	}

	return models.AIModel{}, false
}

func mergeModelMetadata(base, incoming models.AIModel, authoritative bool) models.AIModel {
	out := base
	if authoritative {
		if incoming.Name != "" {
			out.Name = incoming.Name
		}
		if incoming.ContextWindow != nil {
			out.ContextWindow = incoming.ContextWindow
		}
		if incoming.OutputLimit != nil {
			out.OutputLimit = incoming.OutputLimit
		}
		if incoming.ReleaseDate != nil {
			out.ReleaseDate = incoming.ReleaseDate
		}
	} else {
		if out.Name == "" {
			out.Name = incoming.Name
		}
		if out.ContextWindow == nil && incoming.ContextWindow != nil {
			out.ContextWindow = incoming.ContextWindow
		}
		if out.OutputLimit == nil && incoming.OutputLimit != nil {
			out.OutputLimit = incoming.OutputLimit
		}
		if out.ReleaseDate == nil && incoming.ReleaseDate != nil {
			out.ReleaseDate = incoming.ReleaseDate
		}
	}

	if incoming.IntelligenceIndex != nil {
		out.IntelligenceIndex = incoming.IntelligenceIndex
	}
	if authoritative {
		out.SupportsText = incoming.SupportsText
	}
	out.SupportsVision = base.SupportsVision || incoming.SupportsVision
	out.SupportsReasoning = base.SupportsReasoning || incoming.SupportsReasoning
	return out
}
