package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"plancomparison/migrations"
	"plancomparison/models"
	"plancomparison/store"
)

func openTestDB(t *testing.T) (*db.DB, context.Context) {
	t.Helper()

	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite::memory:",
		"OTEL_SDK_DISABLED": "true",
		"CACHE_STORE":       "memory",
		"SESSION_DRIVER":    "memory",
	}), laraveltest.RefreshDatabase)

	ctx := client.Context()
	return db.From(ctx), ctx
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

// saveWholePayload mirrors the removed SaveSyncedDatabase test helper: save a
// whole payload through the per-provider path, then record one snapshot.
func saveWholePayload(t *testing.T, ctx context.Context, payload models.DatabasePayload, now time.Time, rolledBack bool) models.PlanSnapshot {
	t.Helper()
	if err := (store.Store{}).SaveProviderPayload(ctx, payload, true, now); err != nil {
		t.Fatalf("SaveProviderPayload: %v", err)
	}
	snap, err := (store.Store{}).RecordSnapshot(ctx, now, rolledBack)
	if err != nil {
		t.Fatalf("RecordSnapshot: %v", err)
	}
	return snap
}

func TestEnsureSeededIsIdempotent(t *testing.T) {
	conn, ctx := openTestDB(t)

	t1 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)

	if err := (store.Store{}).EnsureSeeded(ctx, t1); err != nil {
		t.Fatalf("first EnsureSeeded: %v", err)
	}
	if err := (store.Store{}).EnsureSeeded(ctx, t2); err != nil {
		t.Fatalf("second EnsureSeeded: %v", err)
	}

	var providerCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_providers").Scan(&providerCount); err != nil {
		t.Fatalf("count providers: %v", err)
	}
	if providerCount != 7 {
		t.Fatalf("expected 7 providers, got %d", providerCount)
	}

	var planCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plans").Scan(&planCount); err != nil {
		t.Fatalf("count plans: %v", err)
	}
	if planCount != 8 {
		t.Fatalf("expected 8 plans, got %d", planCount)
	}

	payload, snap, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if snap != nil {
		t.Fatalf("expected nil snapshot, got %+v", snap)
	}
	if len(payload.Providers) != 7 ||
		payload.Providers[0].ID != "command-code" || payload.Providers[0].Name != "Command Code" ||
		payload.Providers[1].ID != "opencode" || payload.Providers[1].Name != "OpenCode Go" ||
		payload.Providers[2].ID != "opendesign" || payload.Providers[2].Name != "OpenDesign" ||
		payload.Providers[3].ID != "openkodo" || payload.Providers[3].Name != "OpenKodo" ||
		payload.Providers[4].ID != "routerplus" || payload.Providers[4].Name != "RouterPlus" ||
		payload.Providers[5].ID != "tokenharbor" || payload.Providers[5].Name != "Token Harbor" ||
		payload.Providers[6].ID != "vercel" || payload.Providers[6].Name != "Vercel" {
		t.Fatalf("unexpected providers: %+v", payload.Providers)
	}
	if len(payload.Plans) != 8 {
		t.Fatalf("expected 8 plans, got %d", len(payload.Plans))
	}

	cmdPlan := payload.Plans[0]
	if cmdPlan.ID != "cmd-go" || cmdPlan.ProviderID != "command-code" || cmdPlan.Name != "Go Plan" {
		t.Fatalf("unexpected cmd-go identity: %+v", cmdPlan)
	}
	if cmdPlan.MonthlyPriceUSD != 1 || cmdPlan.MonthlyCreditUSD != 10 || cmdPlan.HasAPIAccess {
		t.Fatalf("unexpected cmd-go pricing/access: %+v", cmdPlan)
	}
	if cmdPlan.Limit5hUSD == nil || *cmdPlan.Limit5hUSD != 3 || cmdPlan.LimitWeeklyUSD == nil || *cmdPlan.LimitWeeklyUSD != 6 || cmdPlan.LimitMonthlyUSD != 10 {
		t.Fatalf("unexpected cmd-go dollar limits: %+v", cmdPlan)
	}
	if cmdPlan.Limit5hPercent == nil || *cmdPlan.Limit5hPercent != 30 || cmdPlan.LimitWeeklyPercent == nil || *cmdPlan.LimitWeeklyPercent != 60 || cmdPlan.LimitMonthlyPercent == nil || *cmdPlan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected cmd-go percent limits: %+v", cmdPlan)
	}

	plan := payload.Plans[2]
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

	odPlan := payload.Plans[3]
	if odPlan.ID != "od-go" || odPlan.ProviderID != "opendesign" || odPlan.Name != "OpenDesign Go" {
		t.Fatalf("unexpected od-go identity: %+v", odPlan)
	}
	if odPlan.MonthlyPriceUSD != 10 || odPlan.MonthlyCreditUSD != 220 || !odPlan.HasAPIAccess || odPlan.LimitMonthlyUSD != 220 {
		t.Fatalf("unexpected od-go pricing/limits: %+v", odPlan)
	}
	if odPlan.Limit5hUSD == nil || *odPlan.Limit5hUSD != 18 || odPlan.LimitWeeklyUSD == nil || *odPlan.LimitWeeklyUSD != 55 {
		t.Fatalf("unexpected od-go dollar limits: %+v", odPlan)
	}
	if odPlan.Limit5hPercent == nil || *odPlan.Limit5hPercent != 8.18 || odPlan.LimitWeeklyPercent == nil || *odPlan.LimitWeeklyPercent != 25 || odPlan.LimitMonthlyPercent == nil || *odPlan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected od-go percents: %+v", odPlan)
	}

	okLitePlan := payload.Plans[4]
	if okLitePlan.ID != "ok-lite" || okLitePlan.ProviderID != "openkodo" || okLitePlan.Name != "Lite" {
		t.Fatalf("unexpected ok-lite identity: %+v", okLitePlan)
	}
	if okLitePlan.MonthlyPriceUSD != 4.9 || okLitePlan.MonthlyCreditUSD != 40 || !okLitePlan.HasAPIAccess || okLitePlan.LimitMonthlyUSD != 40 {
		t.Fatalf("unexpected ok-lite pricing/limits: %+v", okLitePlan)
	}
	if okLitePlan.Limit5hUSD == nil || *okLitePlan.Limit5hUSD != 4 || okLitePlan.LimitWeeklyUSD == nil || *okLitePlan.LimitWeeklyUSD != 10 {
		t.Fatalf("unexpected ok-lite dollar limits: %+v", okLitePlan)
	}
	if okLitePlan.Limit5hPercent == nil || *okLitePlan.Limit5hPercent != 10 || okLitePlan.LimitWeeklyPercent == nil || *okLitePlan.LimitWeeklyPercent != 25 || okLitePlan.LimitMonthlyPercent == nil || *okLitePlan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected ok-lite percents: %+v", okLitePlan)
	}

	for _, pl := range payload.Plans {
		if pl.ID == "ok-go" {
			t.Fatalf("seeded plans must not contain ok-go: %+v", payload.Plans)
		}
	}

	routerPlusPlan := payload.Plans[5]
	if routerPlusPlan.ID != "rp-pass" || routerPlusPlan.ProviderID != "routerplus" || routerPlusPlan.Name != "RouterPlus Pass" {
		t.Fatalf("unexpected rp-pass identity: %+v", routerPlusPlan)
	}
	if routerPlusPlan.MonthlyPriceUSD != 5 || routerPlusPlan.MonthlyCreditUSD != 125 || !routerPlusPlan.HasAPIAccess || routerPlusPlan.LimitMonthlyUSD != 125 {
		t.Fatalf("unexpected rp-pass pricing/limits: %+v", routerPlusPlan)
	}
	if routerPlusPlan.Limit5hUSD != nil || routerPlusPlan.Limit5hPercent != nil ||
		routerPlusPlan.LimitWeeklyUSD != nil || routerPlusPlan.LimitWeeklyPercent != nil ||
		routerPlusPlan.LimitMonthlyPercent == nil || *routerPlusPlan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected rp-pass window fields: %+v", routerPlusPlan)
	}

	vercelPlan := payload.Plans[7]
	if vercelPlan.ID != "vc-pass" || vercelPlan.ProviderID != "vercel" || vercelPlan.Name != "Vercel Token Pass" {
		t.Fatalf("unexpected vc-pass identity: %+v", vercelPlan)
	}
	if vercelPlan.MonthlyPriceUSD != 5 || vercelPlan.MonthlyCreditUSD != 100 || !vercelPlan.HasAPIAccess || vercelPlan.LimitMonthlyUSD != 100 {
		t.Fatalf("unexpected vc-pass pricing/limits: %+v", vercelPlan)
	}
	if vercelPlan.Limit5hPercent == nil || *vercelPlan.Limit5hPercent != 20 || vercelPlan.LimitMonthlyPercent == nil || *vercelPlan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected vc-pass percents: %+v", vercelPlan)
	}

}

func TestHasEstimates(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	has, err := (store.Store{}).HasEstimates(ctx, "oc-go")
	if err != nil {
		t.Fatalf("HasEstimates empty: %v", err)
	}
	if has {
		t.Fatalf("expected HasEstimates=false on empty db")
	}

	payload := models.DatabasePayload{
		Models: []models.AIModel{
			{ID: "m1", Name: "Model 1", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "m1", Tier: "standard", Input: 1, Output: 2, CacheRead: 0.5},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "m1", MonthlyCreditsUSD: 60},
		},
	}
	saveWholePayload(t, ctx, payload, now, false)

	has, err = (store.Store{}).HasEstimates(ctx, "oc-go")
	if err != nil {
		t.Fatalf("HasEstimates populated: %v", err)
	}
	if !has {
		t.Fatalf("expected HasEstimates=true after sync")
	}

	other, err := (store.Store{}).HasEstimates(ctx, "other-plan")
	if err != nil {
		t.Fatalf("HasEstimates other-plan: %v", err)
	}
	if other {
		t.Fatalf("expected HasEstimates=false for non-existent plan")
	}
}

func TestSaveProviderPayloadPrunesOrphansAndKeeps3Snapshots(t *testing.T) {
	conn, ctx := openTestDB(t)
	baseTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, baseTime); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	fetched1 := baseTime
	sync1 := models.DatabasePayload{
		Models: []models.AIModel{
			{
				ID:                "m1",
				Name:              "Model One",
				ContextWindow:     ptrInt64(128000),
				OutputLimit:       ptrInt64(8192),
				SupportsText:      true,
				SupportsReasoning: true,
				IntelligenceIndex: ptrFloat(45.5),
				ReleaseDate:       ptrStr("2026-10-01"),
			},
			{
				ID:           "m2",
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

	snap1 := saveWholePayload(t, ctx, sync1, baseTime, false)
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
					Name:              "Model One Updated",
					ContextWindow:     ptrInt64(200000),
					SupportsText:      true,
					SupportsVision:    true,
					SupportsReasoning: true,
					IntelligenceIndex: ptrFloat(48.2),
					ReleaseDate:       ptrStr("2026-10-01"),
				},
				{
					ID:           "m3",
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

		snap := saveWholePayload(t, ctx, payload, syncTime, false)
		if snap.Version != int64(i) {
			t.Fatalf("expected version %d, got %d", i, snap.Version)
		}
	}

	// Verify m2 is pruned from plan_comparison_models, plan_comparison_model_pricing, and plan_comparison_plan_model_estimates.
	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_models WHERE id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in models: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from models, got count=%d", count)
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_model_pricing WHERE model_id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in plan_comparison_model_pricing: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from plan_comparison_model_pricing, got count=%d", count)
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plan_model_estimates WHERE model_id = ?", "m2").Scan(&count); err != nil {
		t.Fatalf("check m2 in plan_comparison_plan_model_estimates: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected m2 pruned from plan_comparison_plan_model_estimates, got count=%d", count)
	}

	// Verify plan_comparison_plan_snapshots retains strictly versions [4, 3, 2].
	rows, err := conn.QueryContext(ctx, "SELECT version FROM plan_comparison_plan_snapshots ORDER BY version DESC, id DESC")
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
	loaded, latestSnap, err := (store.Store{}).LoadDatabase(ctx)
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

func TestRestoreLatestSnapshotRepopulatesEmptyDB(t *testing.T) {
	conn, ctx := openTestDB(t)
	t1 := time.Date(2026, 12, 4, 14, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, t1); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	fetchedStr := t1
	syncPayload := models.DatabasePayload{
		Models: []models.AIModel{
			{
				ID:                "deepseek-v4",
				Name:              "DeepSeek V4",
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

	saveWholePayload(t, ctx, syncPayload, t1, false)

	// Clear relational model/pricing/estimate tables while keeping snapshot.
	for _, table := range []string{"plan_comparison_plan_model_estimates", "plan_comparison_model_pricing", "plan_comparison_models"} {
		if _, err := conn.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("clear %s: %v", table, err)
		}
	}

	restored, snap, err := (store.Store{}).RestoreLatestSnapshot(ctx, t1.Add(10*time.Minute))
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
	loaded, loadedSnap, err := (store.Store{}).LoadDatabase(ctx)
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

	_, _, err := (store.Store{}).RestoreLatestSnapshot(ctx, time.Now().UTC())
	if !errors.Is(err, models.ErrNoSnapshot) {
		t.Fatalf("expected ErrNoSnapshot, got %v", err)
	}
}

func TestLoadDatabaseParsesStringTimestampsAcrossDrivers(t *testing.T) {
	conn, ctx := openTestDB(t)
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_comparison_models (id, name, supports_text, supports_vision, supports_reasoning, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"m-ts", "Timestamp Model", true, false, false, "2026-12-04 15:30:00", "2026-12-04 15:30:00",
	); err != nil {
		t.Fatalf("insert model: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_comparison_plan_model_estimates (plan_id, model_id, monthly_credits_usd, fetched_at) VALUES (?, ?, ?, ?)`,
		"oc-go", "m-ts", 60.0, "2026-12-04 15:30:00",
	); err != nil {
		t.Fatalf("insert estimate with mysql-style timestamp: %v", err)
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_comparison_plan_snapshots (version, fetched_at, rolled_back, model_count, payload, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		1, "2026-12-04 15:30:00.123456", false, 1, `{"models":[],"pricing":[],"plan_models":[]}`, "2026-12-04T15:30:00Z",
	); err != nil {
		t.Fatalf("insert snapshot with string timestamps: %v", err)
	}

	loaded, snap, err := (store.Store{}).LoadDatabase(ctx)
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
			models.DefaultCommandCodeProvider(),
			{ID: "custom-prov", Name: "Custom Provider"},
			models.DefaultProvider(),
		},
		Plans: []models.Plan{
			models.DefaultCommandCodeGoPlan(),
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
			models.DefaultPlan(),
		},
		Models: []models.AIModel{
			{ID: "m-custom", Name: "Custom Model", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{
				ProviderID: "custom-prov", ModelID: "m-custom", Tier: "standard",
				Input: 1.0, Output: 2.0, CacheRead: 0.1,
				PeakWindows: models.NewPeakWindows([]models.PricingWindow{
					{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
				}),
			},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "custom-plan", ModelID: "m-custom", MonthlyCreditsUSD: 100, EstPerMonth: ptrFloat(5000), FetchedAt: &fetchedStr},
		},
	}

	savedSnap := saveWholePayload(t, ctx, syncPayload, t1, false)

	loadedDB, loadedSnap, err := (store.Store{}).LoadDatabase(ctx)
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
	for _, table := range []string{"plan_comparison_plan_model_estimates", "plan_comparison_model_pricing", "plan_comparison_models", "plan_comparison_plans", "plan_comparison_providers"} {
		if _, err := conn.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("clear %s: %v", table, err)
		}
	}

	restored, restoredSnap, err := (store.Store{}).RestoreLatestSnapshot(ctx, t1.Add(5*time.Minute))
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
		`INSERT INTO plan_comparison_plan_snapshots (version, fetched_at, rolled_back, model_count, payload, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		1, now, false, 1, legacyJSON, now,
	); err != nil {
		t.Fatalf("insert legacy snapshot: %v", err)
	}

	restored, snap, err := (store.Store{}).RestoreLatestSnapshot(ctx, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("RestoreLatestSnapshot on legacy payload: %v", err)
	}
	if snap == nil || !snap.RolledBack {
		t.Fatalf("expected rolled_back=true snapshot, got %+v", snap)
	}
	if len(restored.Providers) != 7 || restored.Providers[0].ID != "command-code" || restored.Providers[1].ID != "opencode" || restored.Providers[2].ID != "opendesign" || restored.Providers[3].ID != "openkodo" || restored.Providers[4].ID != "routerplus" || restored.Providers[5].ID != "tokenharbor" || restored.Providers[6].ID != "vercel" {
		t.Fatalf("expected fallback command-code, opencode, opendesign, openkodo, routerplus, tokenharbor and vercel providers, got %+v", restored.Providers)
	}
	if len(restored.Plans) != 8 || restored.Plans[0].ID != "cmd-go" || restored.Plans[1].ID != "cmd-goat" || restored.Plans[2].ID != "oc-go" || restored.Plans[3].ID != "od-go" || restored.Plans[4].ID != "ok-lite" || restored.Plans[5].ID != "rp-pass" || restored.Plans[6].ID != "th-agent" || restored.Plans[7].ID != "vc-pass" {
		t.Fatalf("expected fallback cmd-go, cmd-goat, oc-go, od-go, ok-lite, rp-pass, th-agent and vc-pass plans, got %+v", restored.Plans)
	}
	if len(restored.Models) != 1 || restored.Models[0].ID != "legacy-m" {
		t.Fatalf("expected restored legacy-m model, got %+v", restored.Models)
	}
}

func TestSaveProviderPayloadMatchesExistingDBModelsAndPreservesMetadata(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	ocPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultProvider()},
		Plans:     []models.Plan{models.DefaultPlan()},
		Models: []models.AIModel{
			{
				ID:                "deepseek-v4.1-flash",
				Name:              "DeepSeek V4.1 Flash",
				ContextWindow:     ptrInt64(128000),
				OutputLimit:       ptrInt64(16384),
				SupportsText:      false,
				SupportsReasoning: true,
				IntelligenceIndex: ptrFloat(32.4),
				ReleaseDate:       ptrStr("2026-10-01"),
			},
			{
				ID:                "hy4",
				Name:              "Hy4",
				ContextWindow:     ptrInt64(256000),
				SupportsText:      true,
				IntelligenceIndex: ptrFloat(34.6),
				ReleaseDate:       ptrStr("2026-11-04"),
			},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "deepseek-v4.1-flash", Tier: "standard", Input: 0.15, Output: 0.6, CacheRead: 0.003},
			{ProviderID: "opencode", ModelID: "hy4", Tier: "standard", Input: 0.3, Output: 1.2, CacheRead: 0.03},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "deepseek-v4.1-flash", MonthlyCreditsUSD: 60, EstPerMonth: ptrFloat(20000)},
			{PlanID: "oc-go", ModelID: "hy4", MonthlyCreditsUSD: 60, EstPerMonth: ptrFloat(5000)},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, ocPayload, true, now); err != nil {
		t.Fatalf("SaveProviderPayload opencode: %v", err)
	}

	ccPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultCommandCodeProvider()},
		Plans:     []models.Plan{models.DefaultCommandCodeGoPlan()},
		Models: []models.AIModel{
			{
				ID:                "deepseek_v4_1_flash", // normalized ID match against DB's deepseek-v4.1-flash
				Name:              "DeepSeek v4.1 Flash CC",
				ContextWindow:     ptrInt64(64000), // must NOT overwrite existing non-nil ContextWindow or OutputLimit
				OutputLimit:       nil,
				SupportsText:      true,
				SupportsVision:    true, // merges via ||
				SupportsReasoning: false,
				IntelligenceIndex: nil,
				ReleaseDate:       nil,
			},
			{
				ID:           "hy4-preview",
				Name:         "Hy4 Preview",
				SupportsText: true,
			},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "command-code", ModelID: "deepseek_v4_1_flash", Tier: "standard", Input: 0.15, Output: 0.6, CacheRead: 0.003},
			{ProviderID: "command-code", ModelID: "hy4-preview", Tier: "standard", Input: 0.3, Output: 1.2, CacheRead: 0.03},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "cmd-go", ModelID: "deepseek_v4_1_flash", MonthlyCreditsUSD: 10, EstPerMonth: ptrFloat(25000)},
			{PlanID: "cmd-go", ModelID: "hy4-preview", MonthlyCreditsUSD: 6, EstPerMonth: ptrFloat(3000)},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, ccPayload, false, now.Add(time.Second)); err != nil {
		t.Fatalf("SaveProviderPayload command-code: %v", err)
	}

	loaded, _, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if len(loaded.Models) != 3 {
		t.Fatalf("expected 3 models after DB-only merge, got %d: %+v", len(loaded.Models), loaded.Models)
	}
	byID := make(map[string]models.AIModel, len(loaded.Models))
	for _, m := range loaded.Models {
		byID[m.ID] = m
	}
	ds := byID["deepseek-v4.1-flash"]
	if ds.Name != "DeepSeek V4.1 Flash" || ds.OutputLimit == nil || *ds.OutputLimit != 16384 || ds.ContextWindow == nil || *ds.ContextWindow != 128000 || !ds.SupportsText || !ds.SupportsVision || !ds.SupportsReasoning {
		t.Fatalf("unexpected merged deepseek-v4.1-flash metadata: %+v", ds)
	}
	if len(loaded.Pricing) != 4 || len(loaded.PlanModels) != 4 {
		t.Fatalf("expected 4 pricing and 4 plan_models across both providers, got %d / %d", len(loaded.Pricing), len(loaded.PlanModels))
	}
	var remappedEst bool
	for _, pm := range loaded.PlanModels {
		if pm.PlanID == "cmd-go" && pm.ModelID == "deepseek-v4.1-flash" {
			remappedEst = true
		}
	}
	if !remappedEst {
		t.Fatalf("expected cmd-go estimate remapped to DB ID deepseek-v4.1-flash: %+v", loaded.PlanModels)
	}
}

func TestApplyBaseModelFallbacksInheritsAAOnly(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	payload := models.DatabasePayload{
		Providers: models.DefaultProviders(),
		Plans:     models.DefaultPlans(),
		Models: []models.AIModel{
			{ID: "hy4", Name: "Hy4", SupportsText: true, IntelligenceIndex: ptrFloat(34.6), ReleaseDate: ptrStr("2026-11-04")},
			{ID: "hy4-preview", Name: "Hy4 Preview", SupportsText: true},
			{ID: "qwen3.8", Name: "Qwen 3.8", SupportsText: true, IntelligenceIndex: ptrFloat(20.0)},
			{ID: "qwen3.8-flash", Name: "Qwen 3.8 Flash", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "hy4", Tier: "standard", Input: 0.3, Output: 1.2, CacheRead: 0.03},
			{ProviderID: "command-code", ModelID: "hy4-preview", Tier: "standard", Input: 0.3, Output: 1.2, CacheRead: 0.03},
			{ProviderID: "opencode", ModelID: "qwen3.8", Tier: "standard", Input: 0.1, Output: 0.4, CacheRead: 0.01},
			{ProviderID: "command-code", ModelID: "qwen3.8-flash", Tier: "standard", Input: 0.1, Output: 0.4, CacheRead: 0.01},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "hy4", MonthlyCreditsUSD: 60},
			{PlanID: "cmd-go", ModelID: "hy4-preview", MonthlyCreditsUSD: 6},
			{PlanID: "oc-go", ModelID: "qwen3.8", MonthlyCreditsUSD: 60},
			{PlanID: "cmd-go", ModelID: "qwen3.8-flash", MonthlyCreditsUSD: 6},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, payload, true, now); err != nil {
		t.Fatalf("SaveProviderPayload: %v", err)
	}
	if err := (store.Store{}).ApplyBaseModelFallbacks(ctx, now); err != nil {
		t.Fatalf("ApplyBaseModelFallbacks: %v", err)
	}

	loaded, err := (store.Store{}).LoadModels(ctx)
	if err != nil {
		t.Fatalf("LoadModels: %v", err)
	}
	byID := make(map[string]models.AIModel, len(loaded))
	for _, m := range loaded {
		byID[m.ID] = m
	}
	if byID["hy4-preview"].IntelligenceIndex == nil || *byID["hy4-preview"].IntelligenceIndex != 34.6 {
		t.Fatalf("hy4-preview IntelligenceIndex = %v, want 34.6", byID["hy4-preview"].IntelligenceIndex)
	}
	if byID["hy4-preview"].ReleaseDate != nil {
		t.Fatalf("hy4-preview ReleaseDate = %v, want nil (release dates must not be inherited from base models)", *byID["hy4-preview"].ReleaseDate)
	}
	if byID["qwen3.8-flash"].IntelligenceIndex != nil {
		t.Fatalf("qwen3.8-flash must NOT inherit qwen3.8 AA score, got %v", *byID["qwen3.8-flash"].IntelligenceIndex)
	}
}

func TestRecordSnapshotCapturesFullDatabase(t *testing.T) {
	conn, ctx := openTestDB(t)
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, t0); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	payload := models.DatabasePayload{
		Providers: models.DefaultProviders(),
		Plans:     models.DefaultPlans(),
		Models:    []models.AIModel{{ID: "glm-5", Name: "GLM-5", SupportsText: true}},
		Pricing:   []models.ModelPricing{{ProviderID: "opencode", ModelID: "glm-5", Tier: "standard", Input: 1, Output: 2, CacheRead: 0.1}},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "glm-5", MonthlyCreditsUSD: 60},
			{PlanID: "cmd-go", ModelID: "glm-5", MonthlyCreditsUSD: 10},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, payload, true, t0); err != nil {
		t.Fatalf("SaveProviderPayload: %v", err)
	}
	for i := 1; i <= 4; i++ {
		if _, err := (store.Store{}).RecordSnapshot(ctx, t0.Add(time.Duration(i)*time.Minute), false); err != nil {
			t.Fatalf("RecordSnapshot %d: %v", i, err)
		}
	}
	var snapCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plan_snapshots").Scan(&snapCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 3 {
		t.Fatalf("plan_comparison_plan_snapshots count = %d, want 3", snapCount)
	}
	_, latestSnap, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if latestSnap == nil || latestSnap.Version != 4 || len(latestSnap.Payload.V.PlanModels) != 2 {
		t.Fatalf("unexpected latest snapshot: %+v", latestSnap)
	}
}

func TestSaveProviderPayloadResolvesBySlug(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	ocPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultProvider()},
		Plans:     []models.Plan{models.DefaultPlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-1017", Slug: "deepseek-v4-1-flash-1017", Name: "DeepSeek V4.1 Flash 1017", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opencode", ModelID: "deepseek-v4.1-flash-1017", Tier: models.TierStandard, Input: 0.15, Output: 0.6, CacheRead: 0.003},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "oc-go", ModelID: "deepseek-v4.1-flash-1017", MonthlyCreditsUSD: 60, EstPerMonth: ptrFloat(20000)},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, ocPayload, true, now); err != nil {
		t.Fatalf("SaveProviderPayload opencode: %v", err)
	}

	ccPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultCommandCodeProvider()},
		Plans:     []models.Plan{models.DefaultCommandCodeGoPlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4-1-flash-1017-cc", Slug: "deepseek-v4-1-flash-1017", Name: "DeepSeek V4.1 Flash CC", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "command-code", ModelID: "deepseek-v4-1-flash-1017-cc", Tier: models.TierStandard, Input: 0.15, Output: 0.6, CacheRead: 0.003},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "cmd-go", ModelID: "deepseek-v4-1-flash-1017-cc", MonthlyCreditsUSD: 10, EstPerMonth: ptrFloat(25000)},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, ccPayload, false, now.Add(time.Second)); err != nil {
		t.Fatalf("SaveProviderPayload command-code: %v", err)
	}

	loaded, _, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if len(loaded.Models) != 1 {
		t.Fatalf("expected slug resolution onto the existing row (1 model), got %d: %+v", len(loaded.Models), loaded.Models)
	}
	if loaded.Models[0].ID != "deepseek-v4.1-flash-1017" {
		t.Fatalf("resolved model ID = %q, want deepseek-v4.1-flash-1017", loaded.Models[0].ID)
	}
	found := false
	for _, pm := range loaded.PlanModels {
		if pm.PlanID == "cmd-go" && pm.ModelID == "deepseek-v4.1-flash-1017" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected cmd-go estimate remapped by slug to deepseek-v4.1-flash-1017: %+v", loaded.PlanModels)
	}
}

func TestSaveProviderPayloadDoesNotNameMatchAcrossDifferentSlugs(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	legacy := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenDesignProvider()},
		Plans:     []models.Plan{models.DefaultOpenDesignGoPlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-eco", Slug: "deepseek-v4-1-flash-eco", Name: "DeepSeek V4.1 Flash Economy 1214", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opendesign", ModelID: "deepseek-v4.1-flash-eco", Tier: models.TierStandard, Input: 0.105, Output: 0.42, CacheRead: 0.0021},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "od-go", ModelID: "deepseek-v4.1-flash-eco", MonthlyCreditsUSD: 220},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, legacy, false, now); err != nil {
		t.Fatalf("SaveProviderPayload legacy: %v", err)
	}

	next := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenKodoProvider()},
		Plans:     []models.Plan{models.DefaultOpenKodoLitePlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-economy-1214", Slug: "deepseek-v4-1-flash-economy-1214", Name: "DeepSeek V4.1 Flash Economy 1214", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy-1214", Tier: models.TierStandard, Input: 0.12, Output: 0.48, CacheRead: 0.002},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "ok-lite", ModelID: "deepseek-v4.1-flash-economy-1214", MonthlyCreditsUSD: 40},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, next, false, now.Add(time.Second)); err != nil {
		t.Fatalf("SaveProviderPayload next: %v", err)
	}

	loaded, _, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	foundNewModel := false
	for _, m := range loaded.Models {
		if m.ID == "deepseek-v4.1-flash-economy-1214" {
			foundNewModel = true
		}
	}
	if !foundNewModel {
		t.Fatalf("expected distinct slug model deepseek-v4.1-flash-economy-1214, got %+v", loaded.Models)
	}
	foundNewPricing := false
	for _, p := range loaded.Pricing {
		if p.ProviderID == "openkodo" && p.ModelID == "deepseek-v4.1-flash-economy-1214" {
			foundNewPricing = true
		}
		if p.ProviderID == "openkodo" && p.ModelID == "deepseek-v4.1-flash-eco" {
			t.Fatalf("openkodo pricing was incorrectly name-matched onto legacy model: %+v", p)
		}
	}
	if !foundNewPricing {
		t.Fatalf("missing openkodo pricing for deepseek-v4.1-flash-economy-1214: %+v", loaded.Pricing)
	}
}

func TestSaveProviderPayloadDoesNotNameCollapseDistinctModels(t *testing.T) {
	_, ctx := openTestDB(t)
	now := time.Date(2026, 12, 26, 7, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	openDesignPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenDesignProvider()},
		Plans:     []models.Plan{models.DefaultOpenDesignGoPlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-economy", Slug: "deepseek-v4-1-flash-economy", Name: "DeepSeek V4.1 Flash Eco", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "opendesign", ModelID: "deepseek-v4.1-flash-economy", Tier: models.TierStandard, Input: 0.105, Output: 0.42, CacheRead: 0.0021},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "od-go", ModelID: "deepseek-v4.1-flash-economy", MonthlyCreditsUSD: 220},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, openDesignPayload, false, now); err != nil {
		t.Fatalf("SaveProviderPayload opendesign: %v", err)
	}

	openKodoPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenKodoProvider()},
		Plans:     []models.Plan{models.DefaultOpenKodoLitePlan()},
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-economy", Slug: "deepseek-v4-1-flash-economy", Name: "DeepSeek V4.1 Flash Eco", SupportsText: true},
			{ID: "deepseek-v4.1-flash-economy-1214", Slug: "deepseek-v4-1-flash-economy-1214", Name: "DeepSeek V4.1 Flash Economy 1214", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy", Tier: models.TierStandard, Input: 0.15, Output: 0.6, CacheRead: 0.003},
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy", Tier: models.TierPeak, Input: 0.3, Output: 1.2, CacheRead: 0.006},
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy-1214", Tier: models.TierStandard, Input: 0.12, Output: 0.48, CacheRead: 0.002},
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy-1214", Tier: models.TierPeak, Input: 0.24, Output: 0.96, CacheRead: 0.005},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "ok-lite", ModelID: "deepseek-v4.1-flash-economy", MonthlyCreditsUSD: 20, EstPerMonth: ptrFloat(9600)},
			{PlanID: "ok-lite", ModelID: "deepseek-v4.1-flash-economy-1214", MonthlyCreditsUSD: 40, EstPerMonth: ptrFloat(24000)},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, openKodoPayload, false, now.Add(time.Second)); err != nil {
		t.Fatalf("SaveProviderPayload openkodo: %v", err)
	}

	loaded, _, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}
	if len(loaded.Models) != 2 {
		t.Fatalf("expected both distinct models, got %d: %+v", len(loaded.Models), loaded.Models)
	}
	modelsByID := make(map[string]models.AIModel, len(loaded.Models))
	for _, m := range loaded.Models {
		modelsByID[m.ID] = m
	}
	for _, id := range []string{"deepseek-v4.1-flash-economy", "deepseek-v4.1-flash-economy-1214"} {
		if _, ok := modelsByID[id]; !ok {
			t.Fatalf("missing model %q in %+v", id, loaded.Models)
		}
	}
	if got := modelsByID["deepseek-v4.1-flash-economy"].Name; got != "DeepSeek V4.1 Flash Eco" {
		t.Fatalf("economy model name = %q, want DeepSeek V4.1 Flash Eco", got)
	}
	if got := modelsByID["deepseek-v4.1-flash-economy-1214"].Name; got != "DeepSeek V4.1 Flash Economy 1214" {
		t.Fatalf("eco model name = %q, want DeepSeek V4.1 Flash Economy 1214", got)
	}

	pricingByKey := make(map[string]models.ModelPricing, len(loaded.Pricing))
	for _, p := range loaded.Pricing {
		pricingByKey[p.ProviderID+":"+p.ModelID+":"+string(p.Tier)] = p
	}
	wantPricing := map[string][3]float64{
		"openkodo:deepseek-v4.1-flash-economy:standard":      {0.15, 0.6, 0.003},
		"openkodo:deepseek-v4.1-flash-economy:peak":          {0.3, 1.2, 0.006},
		"openkodo:deepseek-v4.1-flash-economy-1214:standard": {0.12, 0.48, 0.002},
		"openkodo:deepseek-v4.1-flash-economy-1214:peak":     {0.24, 0.96, 0.005},
	}
	for key, want := range wantPricing {
		got, ok := pricingByKey[key]
		if !ok || got.Input != want[0] || got.Output != want[1] || got.CacheRead != want[2] {
			t.Fatalf("pricing %s = %+v, want %v", key, got, want)
		}
	}

	estimatesByKey := make(map[string]models.PlanModelEstimate, len(loaded.PlanModels))
	for _, pm := range loaded.PlanModels {
		estimatesByKey[pm.PlanID+":"+pm.ModelID] = pm
	}
	wantEstimates := map[string]struct {
		credit float64
		month  float64
	}{
		"ok-lite:deepseek-v4.1-flash-economy":      {20, 9600},
		"ok-lite:deepseek-v4.1-flash-economy-1214": {40, 24000},
	}
	for key, want := range wantEstimates {
		got, ok := estimatesByKey[key]
		if !ok || got.MonthlyCreditsUSD != want.credit || got.EstPerMonth == nil || *got.EstPerMonth != want.month {
			t.Fatalf("estimate %s = %+v, want credit %v month %v", key, got, want.credit, want.month)
		}
	}
}

func TestRestoreLatestSnapshotDoesNotResurrectRemovedOpenKodoGoPlan(t *testing.T) {
	conn, ctx := openTestDB(t)
	now := time.Date(2026, 12, 27, 6, 0, 0, 0, time.UTC)

	if err := (store.Store{}).EnsureSeeded(ctx, now); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}

	preDropPayload := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenKodoProvider()},
		Plans: []models.Plan{
			models.DefaultOpenKodoLitePlan(),
			{ID: "ok-go", ProviderID: "openkodo", Name: "Go", MonthlyPriceUSD: 9.9, MonthlyCreditUSD: 120, HasAPIAccess: true, LimitMonthlyUSD: 120},
		},
		Models: []models.AIModel{
			{ID: "glm-5.3", Slug: "glm-5-3", Name: "GLM-5.3", SupportsText: true},
			{ID: "deepseek-v4.1-flash-economy-1214", Slug: "deepseek-v4-1-flash-economy-1214", Name: "DeepSeek V4.1 Flash Economy 1214", SupportsText: true},
		},
		Pricing: []models.ModelPricing{
			{ProviderID: "openkodo", ModelID: "glm-5.3", Tier: models.TierStandard, Input: 1.4, Output: 4.4, CacheRead: 0.26},
			{ProviderID: "openkodo", ModelID: "deepseek-v4.1-flash-economy-1214", Tier: models.TierStandard, Input: 0.12, Output: 0.48, CacheRead: 0.002},
		},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "ok-lite", ModelID: "glm-5.3", MonthlyCreditsUSD: 35},
			{PlanID: "ok-go", ModelID: "glm-5.3", MonthlyCreditsUSD: 75},
			{PlanID: "ok-go", ModelID: "deepseek-v4.1-flash-economy-1214", MonthlyCreditsUSD: 40},
		},
	}
	if _, err := conn.ExecContext(
		ctx,
		`INSERT INTO plan_comparison_plan_snapshots (version, fetched_at, rolled_back, model_count, payload, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		1, now, false, 2, payloadJSON(t, preDropPayload), now,
	); err != nil {
		t.Fatalf("insert pre-drop snapshot: %v", err)
	}

	restored, snap, err := (store.Store{}).RestoreLatestSnapshot(ctx, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("RestoreLatestSnapshot: %v", err)
	}
	if snap == nil || !snap.RolledBack {
		t.Fatalf("expected rolled_back snapshot, got %+v", snap)
	}

	assertNoOkGo := func(label string, p models.DatabasePayload) {
		t.Helper()
		for _, pl := range p.Plans {
			if pl.ID == "ok-go" {
				t.Fatalf("%s: restored ok-go plan: %+v", label, pl)
			}
		}
		hasLite := false
		for _, pm := range p.PlanModels {
			if pm.PlanID == "ok-go" {
				t.Fatalf("%s: restored ok-go estimate: %+v", label, pm)
			}
			if pm.PlanID == "ok-lite" {
				hasLite = true
			}
		}
		if !hasLite {
			t.Fatalf("%s: expected ok-lite estimates to survive restore: %+v", label, p.PlanModels)
		}
		for _, m := range p.Models {
			if m.ID == "deepseek-v4.1-flash-economy-1214" {
				t.Fatalf("%s: ok-go-only model -1214 survived: %+v", label, m)
			}
		}
		for _, pr := range p.Pricing {
			if pr.ModelID == "deepseek-v4.1-flash-economy-1214" {
				t.Fatalf("%s: ok-go-only model -1214 pricing survived: %+v", label, pr)
			}
		}
	}
	assertNoOkGo("after restore", restored)

	later := now.Add(2 * time.Minute)
	if err := (store.Store{}).EnsureSeeded(ctx, later); err != nil {
		t.Fatalf("EnsureSeeded after restore: %v", err)
	}
	liteOnly := models.DatabasePayload{
		Providers: []models.Provider{models.DefaultOpenKodoProvider()},
		Plans:     []models.Plan{models.DefaultOpenKodoLitePlan()},
		Models:    []models.AIModel{{ID: "glm-5.3", Slug: "glm-5-3", Name: "GLM-5.3", SupportsText: true}},
		Pricing:   []models.ModelPricing{{ProviderID: "openkodo", ModelID: "glm-5.3", Tier: models.TierStandard, Input: 1.4, Output: 4.4, CacheRead: 0.26}},
		PlanModels: []models.PlanModelEstimate{
			{PlanID: "ok-lite", ModelID: "glm-5.3", MonthlyCreditsUSD: 35},
		},
	}
	if err := (store.Store{}).SaveProviderPayload(ctx, liteOnly, false, later); err != nil {
		t.Fatalf("SaveProviderPayload after restore: %v", err)
	}
	loadedAfter, _, err := (store.Store{}).LoadDatabase(ctx)
	if err != nil {
		t.Fatalf("LoadDatabase after sync: %v", err)
	}
	assertNoOkGo("after subsequent lite-only sync", loadedAfter)
}
