package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"plancomparison/models"
)

// Store is the persistence adapter for plan-comparison data. It is stateless;
// all execution state travels in the context (framework DB/transaction scope).
type Store struct{}

const maxSnapshotCount = 3

// SaveProviderPayload atomically persists one provider's payload (the adapter owns the transaction).
func (s Store) SaveProviderPayload(
	ctx context.Context,
	payload models.DatabasePayload,
	authoritativeMetadata bool,
	now time.Time,
) error {
	return db.Transaction(ctx, func(txCtx context.Context) error {
		return s.saveProviderPayload(txCtx, payload, authoritativeMetadata, now)
	})
}

// saveProviderPayload resolves incoming models strictly against existing DB models,
// merges metadata non-destructively (preserving richer fields when !authoritativeMetadata),
// replaces only that provider's pricing and plan estimates, and prunes orphaned models.
func (s Store) saveProviderPayload(
	ctx context.Context,
	payload models.DatabasePayload,
	authoritativeMetadata bool,
	now time.Time,
) error {
	now = normalizeNow(ctx, now)

	if err := ensureRequiredSeedRows(ctx, payload, now); err != nil {
		return err
	}

	dbModels, err := s.LoadModels(ctx)
	if err != nil {
		return err
	}

	resolved := resolveProviderPayload(payload, dbModels, authoritativeMetadata)
	return applySyncedEntities(ctx, resolved, now)
}
func normalizeNow(ctx context.Context, t time.Time) time.Time {
	if t.IsZero() {
		return date.Now(ctx).UTC()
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
		WhereNotIn("id", db.Table("plan_comparison_plan_model_estimates").Select("model_id")).
		WhereNotIn("id", db.Table("plan_comparison_model_pricing").Select("model_id")).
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

var idSepReplacer = strings.NewReplacer(".", "-", "_", "-")

func normID(id string) string {
	return idSepReplacer.Replace(strings.ToLower(strings.TrimSpace(id)))
}
func resolveProviderPayload(
	payload models.DatabasePayload,
	dbModels []models.AIModel,
	authoritative bool,
) models.DatabasePayload {
	matchedModels := make([]models.AIModel, len(payload.Models))
	hasMatch := make([]bool, len(payload.Models))
	claimed := make(map[string]struct{}, len(payload.Models))

	for i, incoming := range payload.Models {
		if matched, ok := resolveModelStrong(incoming, dbModels); ok {
			matchedModels[i] = matched
			hasMatch[i] = true
			claimed[matched.ID] = struct{}{}
		}
	}
	for i, incoming := range payload.Models {
		if hasMatch[i] {
			continue
		}
		if matched, ok := resolveModelByName(incoming, dbModels, claimed); ok {
			matchedModels[i] = matched
			hasMatch[i] = true
			claimed[matched.ID] = struct{}{}
		}
	}

	remap := make(map[string]string, len(payload.Models))
	mergedIdx := make(map[string]int, len(payload.Models))
	resolvedModels := make([]models.AIModel, 0, len(payload.Models))

	for i, incoming := range payload.Models {
		var merged models.AIModel
		if hasMatch[i] {
			merged = mergeModelMetadata(matchedModels[i], incoming, authoritative)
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

	resolvedNames := make(map[string]int, len(resolvedModels))
	for _, m := range resolvedModels {
		if name := strings.TrimSpace(m.Name); name != "" {
			resolvedNames[name]++
		}
	}
	incomingNames := make(map[string][]string, len(payload.Models))
	for _, incoming := range payload.Models {
		targetID := remap[incoming.ID]
		name := strings.TrimSpace(incoming.Name)
		if name == "" {
			continue
		}
		seenName := false
		for _, existing := range incomingNames[targetID] {
			if existing == name {
				seenName = true
				break
			}
		}
		if !seenName {
			incomingNames[targetID] = append(incomingNames[targetID], name)
		}
	}
	for i := range resolvedModels {
		m := &resolvedModels[i]
		current := strings.TrimSpace(m.Name)
		if current == "" || resolvedNames[current] <= 1 {
			continue
		}
		for _, candidate := range incomingNames[m.ID] {
			if candidate == current || resolvedNames[candidate] > 0 {
				continue
			}
			resolvedNames[current]--
			m.Name = candidate
			resolvedNames[candidate]++
			break
		}
	}

	seenPricing := make(map[string]struct{}, len(payload.Pricing))
	resolvedPricing := make([]models.ModelPricing, 0, len(payload.Pricing))
	for _, pr := range payload.Pricing {
		if targetID, ok := remap[pr.ModelID]; ok {
			pr.ModelID = targetID
		}
		key := pr.ProviderID + ":" + pr.ModelID + ":" + string(pr.Tier)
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
func resolveModelStrong(incoming models.AIModel, dbModels []models.AIModel) (models.AIModel, bool) {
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

	if incoming.Slug != "" {
		var found models.AIModel
		matches := 0
		for _, dbm := range dbModels {
			if dbm.Slug != "" && strings.EqualFold(dbm.Slug, incoming.Slug) {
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
func resolveModelByName(
	incoming models.AIModel,
	dbModels []models.AIModel,
	claimed map[string]struct{},
) (models.AIModel, bool) {
	targetName := models.MatchName(incoming.Name)
	if targetName == "" {
		return models.AIModel{}, false
	}

	var found models.AIModel
	matches := 0
	for _, dbm := range dbModels {
		if _, isClaimed := claimed[dbm.ID]; isClaimed {
			continue
		}
		if incoming.Slug != "" && dbm.Slug != "" && !strings.EqualFold(incoming.Slug, dbm.Slug) {
			continue
		}
		if models.MatchName(dbm.Name) == targetName {
			found = dbm
			matches++
		}
	}
	if matches == 1 {
		return found, true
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
		if incoming.Slug != "" {
			out.Slug = incoming.Slug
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
		if out.Slug == "" && incoming.Slug != "" {
			out.Slug = incoming.Slug
		}
	}

	if incoming.IntelligenceIndex != nil {
		out.IntelligenceIndex = incoming.IntelligenceIndex
	}
	if authoritative {
		out.SupportsText = incoming.SupportsText
	} else {
		out.SupportsText = base.SupportsText || incoming.SupportsText
	}
	out.SupportsVision = base.SupportsVision || incoming.SupportsVision
	out.SupportsReasoning = base.SupportsReasoning || incoming.SupportsReasoning
	return out
}
