package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"plancomparison/migrations"
	"plancomparison/models"
	"plancomparison/store"
)

func openTestDB(t *testing.T) (*db.DB, context.Context) {
	t.Helper()

	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})

	ctx := conn.Context(context.Background())
	for _, m := range migrations.All {
		if err := m.Run(ctx); err != nil {
			t.Fatalf("run migration %s: %v", m.Name, err)
		}
	}

	return conn, ctx
}

func ptrStr(v string) *string     { return &v }
func ptrInt64(v int64) *int64     { return &v }
func ptrFloat(v float64) *float64 { return &v }

func payloadJSON(t *testing.T, payload models.DatabasePayload) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(raw)
}

func TestEnsureSeededIsIdempotent(t *testing.T) {
	conn, ctx := openTestDB(t)

	t1 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)

	if err := store.EnsureSeeded(ctx, t1); err != nil {
		t.Fatalf("first EnsureSeeded: %v", err)
	}
	if err := store.EnsureSeeded(ctx, t2); err != nil {
		t.Fatalf("second EnsureSeeded: %v", err)
	}

	var providerCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM providers").Scan(&providerCount); err != nil {
		t.Fatalf("count providers: %v", err)
	}
	if providerCount != 1 {
		t.Fatalf("expected 1 provider, got %d", providerCount)
	}

	var planCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plans").Scan(&planCount); err != nil {
		t.Fatalf("count plans: %v", err)
	}
	if planCount != 2 {
		t.Fatalf("expected 2 plans, got %d", planCount)
	}

	payload, snap, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if snap != nil {
		t.Fatalf("expected nil snapshot, got %+v", snap)
	}
	if len(payload.Providers) != 1 || payload.Providers[0].ID != "opencode" || payload.Providers[0].Name != "OpenCode Go" {
		t.Fatalf("unexpected providers: %+v", payload.Providers)
	}
	if len(payload.Plans) != 2 {
		t.Fatalf("expected 2 plans, got %d", len(payload.Plans))
	}

	plan := payload.Plans[0]
	if plan.ID != "oc-go" || plan.ProviderID != "opencode" || plan.Name != "OpenCode Go" {
		t.Fatalf("unexpected plan identity: %+v", plan)
	}
	if plan.MonthlyPriceUSD != 10 || plan.MonthlyCreditUSD != 60 || !plan.HasAPIAccess {
		t.Fatalf("unexpected plan pricing/access: %+v", plan)
	}
	if plan.Limit5hUSD == nil || *plan.Limit5hUSD != 12 {
		t.Fatalf("expected Limit5hUSD=12, got %v", plan.Limit5hUSD)
	}
	if plan.LimitWeeklyUSD == nil || *plan.LimitWeeklyUSD != 30 {
		t.Fatalf("expected LimitWeeklyUSD=30, got %v", plan.LimitWeeklyUSD)
	}
	if plan.LimitMonthlyUSD != 60 {
		t.Fatalf("expected LimitMonthlyUSD=60, got %v", plan.LimitMonthlyUSD)
	}
	if plan.Limit5hPercent == nil || *plan.Limit5hPercent != 20 {
		t.Fatalf("expected Limit5hPercent=20, got %v", plan.Limit5hPercent)
	}
	if plan.LimitWeeklyPercent == nil || *plan.LimitWeeklyPercent != 50 {
		t.Fatalf("expected LimitWeeklyPercent=50, got %v", plan.LimitWeeklyPercent)
	}
	if plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("expected LimitMonthlyPercent=100, got %v", plan.LimitMonthlyPercent)
	}
	if plan.WeeklyWindowDays != nil {
		t.Fatalf("expected WeeklyWindowDays=nil, got %v", *plan.WeeklyWindowDays)
	}

	plusPlan := payload.Plans[1]
	if plusPlan.ID != "oc-go-plus" || plusPlan.ProviderID != "opencode" || plusPlan.Name != "OpenCode Go Plus" {
		t.Fatalf("unexpected go-plus identity: %+v", plusPlan)
	}
	if plusPlan.MonthlyPriceUSD != 40 || plusPlan.MonthlyCreditUSD != 240 || !plusPlan.HasAPIAccess || plusPlan.LimitMonthlyUSD != 240 {
		t.Fatalf("unexpected go-plus pricing/access: %+v", plusPlan)
	}
	if plusPlan.Limit5hUSD == nil || *plusPlan.Limit5hUSD != 48 || plusPlan.LimitWeeklyUSD == nil || *plusPlan.LimitWeeklyUSD != 120 {
		t.Fatalf("unexpected go-plus limits: %+v", plusPlan)
	}
}

func TestHasEstimates(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	if err := store.EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	has, err := store.HasEstimates(ctx, "oc-go")
	if err != nil {
		t.Fatalf("HasEstimates empty: %v", err)
	}
	if has {
		t.Fatalf("expected HasEstimates=false on empty db")
	}

	payload := models.DatabasePayload{
		Models: []models.AIModel{
			{ID: "m1", Slug: "m1", Name: "Model 1", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "m1", Tier: "standard", Input: 1, Output: 2, CacheRead: 0.5},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "m1", MonthlyCreditsUSD: 60},
		},
	}
	if _, err := store.SaveSyncedDatabase(ctx, payload, now, false); err != nil {
		t.Fatalf("SaveSyncedDatabase: %v", err)
	}

	has, err = store.HasEstimates(ctx, "oc-go")
	if err != nil {
		t.Fatalf("HasEstimates populated: %v", err)
	}
	if !has {
		t.Fatalf("expected HasEstimates=true after sync")
	}

	other, err := store.HasEstimates(ctx, "other-plan")
	if err != nil {
		t.Fatalf("HasEstimates other-plan: %v", err)
	}
	if other {
		t.Fatalf("expected HasEstimates=false for non-existent plan")
	}
}

func TestSaveSyncedDatabasePrunesOrphansAndKeeps3Snapshots(t *testing.T) {
	conn, ctx := openTestDB(t)
	baseTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	if err := store.EnsureSeeded(ctx, baseTime); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	fetched1 := baseTime
	sync1 := models.DatabasePayload{
		Models: []models.AIModel{
			{
				ID:                "m1",
				Slug:              "m1",
				Name:              "Model One",
				Vendor:            ptrStr("DeepSeek"),
				Family:            ptrStr("deepseek"),
				ContextWindow:     ptrInt64(128000),
				OutputLimit:       ptrInt64(8192),
				SupportsText:      true,
				SupportsReasoning: true,
				IntelligenceIndex: ptrFloat(45.5),
				ReleaseDate:       ptrStr("2026-10-01"),
			},
			{
				ID:           "m2",
				Slug:         "m2",
				Name:         "Model Two",
				SupportsText: true,
			},
		},
		Pricing: []models.ModelPricing{
			{
				ProviderID: "opencode",
				ModelID:    "m1",
				Tier:       "standard",
				Input:      0.5,
				Output:     1.5,
				CacheRead:  0.1,
				CacheWrite: ptrFloat(0.2),
			},
			{
				ProviderID:   "opencode",
				ModelID:      "m1",
				Tier:         "peak",
				PeakSchedule: ptrStr("Mon-Fri 01:00-04:00, 06:00-10:00 UTC"),
				Input:        1.0,
				Output:       3.0,
				CacheRead:    0.2,
				CacheWrite:   ptrFloat(0.4),
			},
			{
				ProviderID: "opencode",
				ModelID:    "m2",
				Tier:       "standard",
				Input:      0.2,
				Output:     0.4,
				CacheRead:  0.05,
			},
		},
		PlanModels: []models.PlanModelEstimate{
			{
				PlanID:            "oc-go",
				ModelID:           "m1",
				MonthlyCreditsUSD: 60,
				EstPer5h:          ptrFloat(1000),
				EstPerWeek:        ptrFloat(2500),
				EstPerMonth:       ptrFloat(5000),
				SourceURL:         ptrStr("https://opencode.ai/console/go"),
				FetchedAt:         &fetched1,
			},
			{
				PlanID:            "oc-go",
				ModelID:           "m2",
				MonthlyCreditsUSD: 60,
				EstPer5h:          ptrFloat(2000),
				EstPerWeek:        ptrFloat(5000),
				EstPerMonth:       ptrFloat(10000),
				SourceURL:         ptrStr("https://opencode.ai/console/go"),
				FetchedAt:         &fetched1,
			},
		},
	}

	snap1, err := store.SaveSyncedDatabase(ctx, sync1, baseTime, false)
	if err != nil {
		t.Fatalf("SaveSyncedDatabase sync1: %v", err)
	}
	if snap1.Version != 1 || snap1.ModelCount != 2 || snap1.RolledBack {
		t.Fatalf("unexpected snap1: %+v", snap1)
	}

	// Syncs 2, 3, 4 drop m2 and add m3 (and update m1).
	for i := 2; i <= 4; i++ {
		syncTime := baseTime.Add(time.Duration(i) * time.Minute)
		fetchedStr := syncTime
		payload := models.DatabasePayload{
			Models: []models.AIModel{
				{
					ID:                "m1",
					Slug:              "m1",
					Name:              "Model One Updated",
					Vendor:            ptrStr("DeepSeek"),
					ContextWindow:     ptrInt64(200000),
					SupportsText:      true,
					SupportsVision:    true,
					SupportsReasoning: true,
					IntelligenceIndex: ptrFloat(48.2),
					ReleaseDate:       ptrStr("2026-10-01"),
				},
				{
					ID:           "m3",
					Slug:         "m3",
					Name:         "Model Three",
					SupportsText: true,
				},
			},
			Pricing: []models.ModelPricing{
				{ProviderID: "opencode", ModelID: "m1", Tier: "standard", Input: 0.6, Output: 1.8, CacheRead: 0.12},
				{ProviderID: "opencode", ModelID: "m3", Tier: "standard", Input: 0.3, Output: 0.9, CacheRead: 0.08},
			},
			PlanModels: []models.PlanModelEstimate{
				{
					PlanID:            "oc-go",
					ModelID:           "m1",
					MonthlyCreditsUSD: 60,
					EstPer5h:          ptrFloat(900),
					EstPerWeek:        ptrFloat(2250),
					EstPerMonth:       ptrFloat(4500),
					SourceURL:         ptrStr("https://opencode.ai/console/go"),
					FetchedAt:         &fetchedStr,
				},
				{
					PlanID:            "oc-go",
					ModelID:           "m3",
					MonthlyCreditsUSD: 60,
					EstPer5h:          ptrFloat(1500),
					EstPerWeek:        ptrFloat(3750),
					EstPerMonth:       ptrFloat(7500),
					SourceURL:         ptrStr("https://opencode.ai/console/go"),
					FetchedAt:         &fetchedStr,
				},
			},
		}

		snap, err := store.SaveSyncedDatabase(ctx, payload, syncTime, false)
		if err != nil {
			t.Fatalf("SaveSyncedDatabase sync %d: %v", i, err)
		}
		if snap.Version != int64(i) {
			t.Fatalf("expected version %d, got %d", i, snap.Version)
		}
	}

	// Verify m2 is pruned from models, model_pricing, and plan_model_estimates.
	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM models WHERE id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in models: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from models, got count=%d", count)
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM model_pricing WHERE model_id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in model_pricing: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from model_pricing, got count=%d", count)
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_model_estimates WHERE model_id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in plan_model_estimates: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from plan_model_estimates, got count=%d", count)
	}

	// Verify plan_snapshots retains strictly versions [4, 3, 2].
	rows, err := conn.QueryContext(ctx, "SELECT version FROM plan_snapshots ORDER BY version DESC, id DESC")
	if err != nil {
		t.Fatalf("query snapshot versions: %v", err)
	}
	defer rows.Close()

	var versions []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			t.Fatalf("scan version: %v", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate versions: %v", err)
	}
	if len(versions) != 3 || versions[0] != 4 || versions[1] != 3 || versions[2] != 2 {
		t.Fatalf("expected snapshot versions [4, 3, 2], got %v", versions)
	}

	// Verify LoadDatabase reflects updated m1 and m3 and latest snapshot v4.
	loaded, latestSnap, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if latestSnap == nil || latestSnap.Version != 4 {
		t.Fatalf("expected latest snapshot v4, got %+v", latestSnap)
	}
	if len(loaded.Models) != 2 || len(loaded.Pricing) != 2 || len(loaded.PlanModels) != 2 {
		t.Fatalf("unexpected loaded counts: models=%d pricing=%d plan_models=%d", len(loaded.Models), len(loaded.Pricing), len(loaded.PlanModels))
	}
	if loaded.Models[0].ID != "m1" || loaded.Models[0].Name != "Model One Updated" || !loaded.Models[0].SupportsVision {
		t.Fatalf("expected updated m1, got %+v", loaded.Models[0])
	}
}

func TestSaveSyncedDatabaseHandlesSlugReuseAcrossIDs(t *testing.T) {
	_, ctx := openTestDB(t)
	t1 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	if err := store.EnsureSeeded(ctx, t1); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	sync1 := models.DatabasePayload{
		Models: []models.AIModel{
			{ID: "old-id", Slug: "shared-slug", Name: "Old Model", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "old-id", Tier: "standard", Input: 1, Output: 2, CacheRead: 0.1},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "old-id", MonthlyCreditsUSD: 60},
		},
	}
	if _, err := store.SaveSyncedDatabase(ctx, sync1, t1, false); err != nil {
		t.Fatalf("sync1: %v", err)
	}

	sync2 := models.DatabasePayload{
		Models: []models.AIModel{
			{ID: "new-id", Slug: "shared-slug", Name: "New Model", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "new-id", Tier: "standard", Input: 1.5, Output: 3, CacheRead: 0.2},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "new-id", MonthlyCreditsUSD: 60},
		},
	}
	if _, err := store.SaveSyncedDatabase(ctx, sync2, t1.Add(time.Minute), false); err != nil {
		t.Fatalf("sync2 with reused slug: %v", err)
	}

	loaded, _, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if len(loaded.Models) != 1 || loaded.Models[0].ID != "new-id" || loaded.Models[0].Slug != "shared-slug" {
		t.Fatalf("unexpected models after slug reuse: %+v", loaded.Models)
	}
}

func TestRestoreLatestSnapshotRepopulatesEmptyDB(t *testing.T) {
	conn, ctx := openTestDB(t)
	t1 := time.Date(2026, 12, 4, 14, 0, 0, 0, time.UTC)

	if err := store.EnsureSeeded(ctx, t1); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	fetchedStr := t1
	syncPayload := models.DatabasePayload{
		Models: []models.AIModel{
			{
				ID:                "deepseek-v4",
				Slug:              "deepseek-v4",
				Name:              "DeepSeek V4",
				Vendor:            ptrStr("DeepSeek"),
				ContextWindow:     ptrInt64(131072),
				OutputLimit:       ptrInt64(16384),
				SupportsText:      true,
				SupportsReasoning: true,
				IntelligenceIndex: ptrFloat(52.3),
				ReleaseDate:       ptrStr("2026-11-15"),
			},
		},
		Pricing: []models.ModelPricing{
			{
				ProviderID: "opencode",
				ModelID:    "deepseek-v4",
				Tier:       "standard",
				Input:      0.3,
				Output:     0.9,
				CacheRead:  0.03,
			},
			{
				ProviderID:   "opencode",
				ModelID:      "deepseek-v4",
				Tier:         "peak",
				PeakSchedule: ptrStr("Mon-Fri 01:00-04:00 UTC"),
				Input:        0.6,
				Output:       1.8,
				CacheRead:    0.06,
			},
		},
		PlanModels: []models.PlanModelEstimate{
			{
				PlanID:            "oc-go",
				ModelID:           "deepseek-v4",
				MonthlyCreditsUSD: 60,
				EstPer5h:          ptrFloat(3000),
				EstPerWeek:        ptrFloat(7500),
				EstPerMonth:       ptrFloat(15000),
				SourceURL:         ptrStr("https://opencode.ai/console/go"),
				FetchedAt:         &fetchedStr,
			},
		},
	}

	if _, err := store.SaveSyncedDatabase(ctx, syncPayload, t1, false); err != nil {
		t.Fatalf("SaveSyncedDatabase: %v", err)
	}

	// Clear relational model/pricing/estimate tables while keeping snapshot.
	for _, table := range []string{"plan_model_estimates", "model_pricing", "models"} {
		if _, err := conn.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("clear %s: %v", table, err)
		}
	}

	restored, snap, err := store.RestoreLatestSnapshot(ctx, t1.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("RestoreLatestSnapshot: %v", err)
	}
	if snap == nil || !snap.RolledBack || snap.Version != 1 {
		t.Fatalf("expected rolled_back snapshot v1, got %+v", snap)
	}
	if len(restored.Models) != 1 || restored.Models[0].ID != "deepseek-v4" {
		t.Fatalf("unexpected restored models: %+v", restored.Models)
	}
	if len(restored.Pricing) != 2 {
		t.Fatalf("expected 2 restored pricing rows, got %d", len(restored.Pricing))
	}
	if len(restored.PlanModels) != 1 || restored.PlanModels[0].EstPerMonth == nil || *restored.PlanModels[0].EstPerMonth != 15000 {
		t.Fatalf("unexpected restored plan_models: %+v", restored.PlanModels)
	}
	if restored.PlanModels[0].FetchedAt == nil || !restored.PlanModels[0].FetchedAt.Equal(fetchedStr) {
		t.Fatalf("expected fetched_at %v, got %v", fetchedStr, restored.PlanModels[0].FetchedAt)
	}

	// Verify LoadDatabase reflects restored data and rolled_back=true.
	loaded, loadedSnap, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase after restore: %v", err)
	}
	if loadedSnap == nil || !loadedSnap.RolledBack {
		t.Fatalf("expected persisted rolled_back=true snapshot, got %+v", loadedSnap)
	}
	if len(loaded.Models) != 1 || len(loaded.Pricing) != 2 || len(loaded.PlanModels) != 1 {
		t.Fatalf("unexpected loaded counts after restore: %+v", loaded)
	}
}

func TestRestoreLatestSnapshotReturnsErrNoSnapshotWhenEmpty(t *testing.T) {
	_, ctx := openTestDB(t)

	_, _, err := store.RestoreLatestSnapshot(ctx, time.Now().UTC())
	if !errors.Is(err, store.ErrNoSnapshot) {
		t.Fatalf("expected ErrNoSnapshot, got %v", err)
	}
}

func TestLoadDatabaseParsesStringTimestampsAcrossDrivers(t *testing.T) {
	conn, ctx := openTestDB(t)
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)

	if err := store.EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO models (id, slug, name, supports_text, supports_vision, supports_reasoning, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"m-ts", "m-ts", "Timestamp Model", true, false, false, "2026-12-04 15:30:00", "2026-12-04 15:30:00",
	); err != nil {
		t.Fatalf("insert model: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_model_estimates (plan_id, model_id, monthly_credits_usd, fetched_at) VALUES (?, ?, ?, ?)`,
		"oc-go", "m-ts", 60.0, "2026-12-04 15:30:00",
	); err != nil {
		t.Fatalf("insert estimate with mysql-style timestamp: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_snapshots (version, fetched_at, rolled_back, model_count, payload, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		1, "2026-12-04 15:30:00.123456", false, 1, `{"models":[],"pricing":[],"plan_models":[]}`, "2026-12-04T15:30:00Z",
	); err != nil {
		t.Fatalf("insert snapshot with string timestamps: %v", err)
	}

	loaded, snap, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if len(loaded.PlanModels) != 1 || loaded.PlanModels[0].FetchedAt == nil || !loaded.PlanModels[0].FetchedAt.Equal(time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)) {
		t.Fatalf("unexpected parsed estimate fetched_at: %+v", loaded.PlanModels)
	}
	if snap == nil || snap.CreatedAt.Format(time.RFC3339) != "2026-12-04T15:30:00Z" {
		t.Fatalf("unexpected parsed snapshot timestamps: %+v", snap)
	}
	if snap.FetchedAt.UTC().Hour() != 15 || snap.FetchedAt.UTC().Minute() != 30 {
		t.Fatalf("unexpected snapshot fetched_at: %v", snap.FetchedAt)
	}
}

func TestSnapshotRoundTripAndRestoreIncludesProvidersAndPlans(t *testing.T) {
	conn, ctx := openTestDB(t)
	t1 := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	fetchedStr := t1

	syncPayload := models.DatabasePayload{
		Providers: []models.Provider{
			{ID: "custom-prov", Name: "Custom Provider"},
			{ID: "opencode", Name: "OpenCode Go"},
		},
		Plans: []models.Plan{
			{
				ID:                  "custom-plan",
				ProviderID:          "custom-prov",
				Name:                "Custom Plan",
				MonthlyPriceUSD:     20,
				MonthlyCreditUSD:    100,
				HasAPIAccess:        true,
				LimitMonthlyUSD:     100,
				LimitMonthlyPercent: ptrFloat(100),
			},
			{
				ID:                  "oc-go",
				ProviderID:          "opencode",
				Name:                "OpenCode Go",
				MonthlyPriceUSD:     10,
				MonthlyCreditUSD:    60,
				HasAPIAccess:        true,
				Limit5hUSD:          ptrFloat(12),
				LimitWeeklyUSD:      ptrFloat(30),
				LimitMonthlyUSD:     60,
				Limit5hPercent:      ptrFloat(20),
				LimitWeeklyPercent:  ptrFloat(50),
				LimitMonthlyPercent: ptrFloat(100),
			},
			{
				ID:                  "oc-go-plus",
				ProviderID:          "opencode",
				Name:                "OpenCode Go Plus",
				MonthlyPriceUSD:     40,
				MonthlyCreditUSD:    240,
				HasAPIAccess:        true,
				Limit5hUSD:          ptrFloat(48),
				LimitWeeklyUSD:      ptrFloat(120),
				LimitMonthlyUSD:     240,
				Limit5hPercent:      ptrFloat(20),
				LimitWeeklyPercent:  ptrFloat(50),
				LimitMonthlyPercent: ptrFloat(100),
			},
		},
		Models: []models.AIModel{
			{ID: "m-custom", Slug: "m-custom", Name: "Custom Model", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "custom-prov", ModelID: "m-custom", Tier: "standard", Input: 1.0, Output: 2.0, CacheRead: 0.1},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "custom-plan", ModelID: "m-custom", MonthlyCreditsUSD: 100, EstPerMonth: ptrFloat(5000), FetchedAt: &fetchedStr},
		},
	}

	savedSnap, err := store.SaveSyncedDatabase(ctx, syncPayload, t1, false)
	if err != nil {
		t.Fatalf("SaveSyncedDatabase: %v", err)
	}

	loadedDB, loadedSnap, err := store.LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if loadedSnap == nil {
		t.Fatalf("expected non-nil loaded snapshot")
	}
	if got, want := payloadJSON(t, loadedSnap.Payload.V), payloadJSON(t, savedSnap.Payload.V); got != want {
		t.Fatalf("saved snapshot payload mismatch:\nsaved:  %s\nloaded: %s", want, got)
	}
	if got, want := payloadJSON(t, loadedDB), payloadJSON(t, loadedSnap.Payload.V); got != want {
		t.Fatalf("loaded DB mismatch with snapshot payload:\ndb:   %s\nsnap: %s", got, want)
	}

	// Clear ALL relational tables, including providers and plans.
	for _, table := range []string{"plan_model_estimates", "model_pricing", "models", "plans", "providers"} {
		if _, err := conn.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("clear %s: %v", table, err)
		}
	}

	restored, restoredSnap, err := store.RestoreLatestSnapshot(ctx, t1.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("RestoreLatestSnapshot: %v", err)
	}
	if restoredSnap == nil || !restoredSnap.RolledBack {
		t.Fatalf("expected rolled_back=true snapshot, got %+v", restoredSnap)
	}
	if got, want := payloadJSON(t, restored), payloadJSON(t, savedSnap.Payload.V); got != want {
		t.Fatalf("restored DB mismatch:\nrestored: %s\nexpected: %s", got, want)
	}
}

func TestRestoreLatestSnapshotLegacyPayloadFallback(t *testing.T) {
	conn, ctx := openTestDB(t)
	now := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)

	legacyJSON := `{
		"models": [{"id":"legacy-m","slug":"legacy-m","name":"Legacy Model","supports_text":true}],
		"pricing": [{"provider_id":"opencode","model_id":"legacy-m","tier":"standard","input":0.5,"output":1.0,"cache_read":0.05}],
		"plan_models": [{"plan_id":"oc-go","model_id":"legacy-m","monthly_credits_usd":60}]
	}`
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_snapshots (version, fetched_at, rolled_back, model_count, payload, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		1, now, false, 1, legacyJSON, now,
	); err != nil {
		t.Fatalf("insert legacy snapshot: %v", err)
	}

	restored, snap, err := store.RestoreLatestSnapshot(ctx, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("RestoreLatestSnapshot on legacy payload: %v", err)
	}
	if snap == nil || !snap.RolledBack {
		t.Fatalf("expected rolled_back=true snapshot, got %+v", snap)
	}
	if len(restored.Providers) != 1 || restored.Providers[0].ID != "opencode" {
		t.Fatalf("expected fallback opencode provider, got %+v", restored.Providers)
	}
	if len(restored.Plans) != 2 || restored.Plans[0].ID != "oc-go" || restored.Plans[1].ID != "oc-go-plus" {
		t.Fatalf("expected fallback oc-go and oc-go-plus plans, got %+v", restored.Plans)
	}
	if len(restored.Models) != 1 || restored.Models[0].ID != "legacy-m" {
		t.Fatalf("expected restored legacy-m model, got %+v", restored.Models)
	}
}
