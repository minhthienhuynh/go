package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"plancomparison/models"
)

// ApplyBaseModelFallbacks copies missing IntelligenceIndex values onto variant
// models from sibling base models in the DB using BaseModelCandidates.
// ReleaseDate is never inherited; it comes solely from models.dev via Enricher.
func (s Store) ApplyBaseModelFallbacks(ctx context.Context, now time.Time) error {
	now = normalizeNow(ctx, now)

	dbModels, err := s.LoadModels(ctx)
	if err != nil {
		return err
	}
	byID := make(map[string]models.AIModel, len(dbModels))
	for _, m := range dbModels {
		byID[strings.ToLower(m.ID)] = m
	}

	var updates []models.AIModel
	for _, m := range dbModels {
		if m.IntelligenceIndex != nil {
			continue
		}
		for _, candidate := range models.BaseModelCandidates(m.ID) {
			base, ok := byID[strings.ToLower(candidate)]
			if !ok || base.IntelligenceIndex == nil {
				continue
			}
			v := *base.IntelligenceIndex
			m.IntelligenceIndex = &v
			updates = append(updates, m)
			break
		}
	}

	return upsertModels(ctx, updates, now)
}

// RecordSnapshot writes one versioned PlanSnapshot capturing the current full database
// and retains at most 3 recent snapshots.
func (s Store) RecordSnapshot(
	ctx context.Context,
	fetchedAt time.Time,
	rolledBack bool,
) (models.PlanSnapshot, error) {
	fetchedAt = normalizeNow(ctx, fetchedAt)

	payload, err := s.loadPayload(ctx)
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

// FinalizeSync atomically applies base-model fallbacks, records the end-of-run
// snapshot, and reloads the database (read-your-writes inside one transaction).
func (s Store) FinalizeSync(ctx context.Context, now time.Time) (models.DatabasePayload, *models.PlanSnapshot, error) {
	var loaded models.DatabasePayload
	var loadedSnap *models.PlanSnapshot
	var savedSnap models.PlanSnapshot
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.ApplyBaseModelFallbacks(txCtx, now); err != nil {
			return err
		}
		var err error
		savedSnap, err = s.RecordSnapshot(txCtx, now, false)
		if err != nil {
			return err
		}
		loaded, loadedSnap, err = s.LoadDatabase(txCtx)
		return err
	})
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}
	if loadedSnap == nil {
		loadedSnap = &savedSnap
	}
	return loaded, loadedSnap, nil
}

// RestoreLatestSnapshot repopulates models, pricing, and estimates from the newest snapshot
// and marks that snapshot as rolled_back. The restore runs in its own transaction.
func (s Store) RestoreLatestSnapshot(
	ctx context.Context,
	now time.Time,
) (models.DatabasePayload, *models.PlanSnapshot, error) {
	var restored models.DatabasePayload
	var snap *models.PlanSnapshot
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		var err error
		restored, snap, err = s.restoreLatestSnapshot(txCtx, now)
		return err
	})
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}
	return restored, snap, nil
}

func (s Store) restoreLatestSnapshot(
	ctx context.Context,
	now time.Time,
) (models.DatabasePayload, *models.PlanSnapshot, error) {
	now = normalizeNow(ctx, now)

	snap, err := loadLatestSnapshot(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}
	if snap == nil {
		return models.DatabasePayload{}, nil, models.ErrNoSnapshot
	}

	payload := stripRetiredOpenKodoGoData(snap.Payload.V)
	if _, err := model.Query[models.PlanModelEstimate]().WhereEq("plan_id", "ok-go").Delete(ctx); err != nil {
		return models.DatabasePayload{}, nil, fmt.Errorf("store: clear retired ok-go estimates on restore: %w", err)
	}
	if _, err := model.Query[models.Plan]().WhereEq("id", "ok-go").Delete(ctx); err != nil {
		return models.DatabasePayload{}, nil, fmt.Errorf("store: clear retired ok-go plan on restore: %w", err)
	}

	if err := ensureRequiredSeedRows(ctx, payload, now); err != nil {
		return models.DatabasePayload{}, nil, err
	}
	if err := applySyncedEntities(ctx, payload, now); err != nil {
		return models.DatabasePayload{}, nil, err
	}

	if _, err := model.Query[models.PlanSnapshot]().
		WhereEq("id", snap.ID).
		Update(ctx, db.Values{"rolled_back": true}); err != nil {
		return models.DatabasePayload{}, nil, fmt.Errorf("store: mark snapshot rolled back: %w", err)
	}
	snap.RolledBack = true

	loaded, err := s.loadPayload(ctx)
	if err != nil {
		return models.DatabasePayload{}, nil, err
	}

	return loaded, snap, nil
}

// stripRetiredOpenKodoGoData drops ok-go plan data from older snapshot payloads so
// rollback cannot resurrect a retired plan; OpenKodo pricing is kept only for
// models estimated by ok-lite so ok-go-only models prune cleanly.
func stripRetiredOpenKodoGoData(payload models.DatabasePayload) models.DatabasePayload {
	liteModels := make(map[string]bool)
	plans := make([]models.Plan, 0, len(payload.Plans))
	for _, p := range payload.Plans {
		if p.ID != "ok-go" {
			plans = append(plans, p)
		}
	}
	estimates := make([]models.PlanModelEstimate, 0, len(payload.PlanModels))
	for _, pm := range payload.PlanModels {
		if pm.PlanID == "ok-go" {
			continue
		}
		if pm.PlanID == "ok-lite" {
			liteModels[pm.ModelID] = true
		}
		estimates = append(estimates, pm)
	}
	pricing := make([]models.ModelPricing, 0, len(payload.Pricing))
	for _, pr := range payload.Pricing {
		if pr.ProviderID == "openkodo" && !liteModels[pr.ModelID] {
			continue
		}
		pricing = append(pricing, pr)
	}
	payload.Plans = plans
	payload.PlanModels = estimates
	payload.Pricing = pricing
	return payload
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
