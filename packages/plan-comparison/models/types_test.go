package models_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"plancomparison/models"
)

func TestDatabasePayloadJSONOmitsNilPointersCleanly(t *testing.T) {
	payload := models.DatabasePayload{
		Providers:  []models.Provider{{ID: "opencode", Name: "OpenCode Go"}},
		Plans:      []models.Plan{{ID: "oc-go", ProviderID: "opencode", Name: "OpenCode Go", MonthlyPriceUSD: 10, MonthlyCreditUSD: 60, HasAPIAccess: true, LimitMonthlyUSD: 60}},
		Models:     []models.AIModel{},
		Pricing:    []models.ModelPricing{},
		PlanModels: []models.PlanModelEstimate{},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decodedMap map[string]any
	if err := json.Unmarshal(raw, &decodedMap); err != nil {
		t.Fatalf("unmarshal to map failed: %v", err)
	}
	planMap := decodedMap["plans"].([]any)[0].(map[string]any)
	for _, omitted := range []string{"limit_5h_usd", "limit_weekly_usd", "limit_5h_percent", "limit_weekly_percent", "limit_monthly_percent"} {
		if _, exists := planMap[omitted]; exists {
			t.Fatalf("expected nil plan field %q to be omitted, got JSON: %s", omitted, raw)
		}
	}
	if _, exists := planMap["created_at"]; exists {
		t.Fatalf("expected timestamps to stay internal, got JSON: %s", raw)
	}

	var decoded models.DatabasePayload
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if decoded.Plans[0].ID != "oc-go" || decoded.Providers[0].ID != "opencode" {
		t.Fatalf("unexpected decoded payload: %+v", decoded)
	}
}

func TestModelsJSONRoundTripAndNonNilZeroValues(t *testing.T) {
	ctxWin := int64(131072)
	outLim := int64(16384)
	intel := 42.5
	relDate := "2026-10-01"
	peakSched := "Mon-Fri 01:00-04:00, 06:00-10:00 UTC"
	cacheWrite := 0.0
	est5h := 100.0
	estWeek := 250.0
	estMonth := 500.0
	srcURL := "https://opencode.ai/console/go"
	fetchedAt := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	syncErr := "upstream timeout"

	payload := models.DatabasePayload{
		Providers: []models.Provider{{ID: "opencode", Name: "OpenCode Go"}},
		Plans:     []models.Plan{{ID: "oc-go", ProviderID: "opencode", Name: "OpenCode Go", MonthlyPriceUSD: 10, MonthlyCreditUSD: 60, HasAPIAccess: true, LimitMonthlyUSD: 60}},
		Models: []models.AIModel{{
			ID:                "deepseek-v4.1-flash",
			Name:              "DeepSeek V4.1 Flash",
			ContextWindow:     &ctxWin,
			OutputLimit:       &outLim,
			SupportsText:      true,
			SupportsVision:    false,
			SupportsReasoning: true,
			IntelligenceIndex: &intel,
			ReleaseDate:       &relDate,
		}},
		Pricing: []models.ModelPricing{{
			ProviderID:   "opencode",
			ModelID:      "deepseek-v4.1-flash",
			Tier:         "peak",
			PeakSchedule: &peakSched,
			Input:        0.30,
			Output:       1.20,
			CacheRead:    0.006,
			CacheWrite:   &cacheWrite,
		}},
		PlanModels: []models.PlanModelEstimate{{
			PlanID:            "oc-go",
			ModelID:           "deepseek-v4.1-flash",
			MonthlyCreditsUSD: 60,
			EstPer5h:          &est5h,
			EstPerWeek:        &estWeek,
			EstPerMonth:       &estMonth,
			SourceURL:         &srcURL,
			FetchedAt:         &fetchedAt,
		}},
	}

	syncResult := models.SyncResult{
		Database:   payload,
		FetchedAt:  "2026-12-04T10:00:00Z",
		RolledBack: true,
		SyncError:  &syncErr,
	}
	rawSync, err := json.Marshal(syncResult)
	if err != nil {
		t.Fatalf("marshal SyncResult failed: %v", err)
	}
	if bytes.Contains(rawSync, []byte(`"slug"`)) {
		t.Fatalf("expected marshaled AIModel JSON to omit slug, got: %s", rawSync)
	}
	var decodedSync models.SyncResult
	if err := json.Unmarshal(rawSync, &decodedSync); err != nil {
		t.Fatalf("unmarshal SyncResult failed: %v", err)
	}
	if len(decodedSync.Database.Pricing) != 1 {
		t.Fatalf("unexpected pricing count: %d", len(decodedSync.Database.Pricing))
	}
	if decodedSync.Database.Pricing[0].CacheWrite == nil || *decodedSync.Database.Pricing[0].CacheWrite != 0 {
		t.Fatalf("expected non-nil zero CacheWrite to be preserved, got: %v", decodedSync.Database.Pricing[0].CacheWrite)
	}
	if decodedSync.SyncError == nil || *decodedSync.SyncError != syncErr {
		t.Fatalf("expected SyncError %q, got %v", syncErr, decodedSync.SyncError)
	}

	snap := models.PlanSnapshot{
		ID:         1,
		Version:    2,
		FetchedAt:  fetchedAt,
		RolledBack: false,
		ModelCount: 1,
		Payload:    db.NewJSON(payload),
		CreatedAt:  fetchedAt,
	}
	rawSnap, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal PlanSnapshot failed: %v", err)
	}
	var decodedSnap models.PlanSnapshot
	if err := json.Unmarshal(rawSnap, &decodedSnap); err != nil {
		t.Fatalf("unmarshal PlanSnapshot failed: %v", err)
	}
	if decodedSnap.Version != 2 || decodedSnap.ModelCount != 1 || len(decodedSnap.Payload.V.Models) != 1 {
		t.Fatalf("unexpected snapshot: %+v", decodedSnap)
	}
}

func TestDefaultOpenKodoSeedRows(t *testing.T) {
	provider := models.DefaultOpenKodoProvider()
	if provider.ID != "openkodo" || provider.Name != "OpenKodo" {
		t.Fatalf("unexpected provider: %+v", provider)
	}

	plan := models.DefaultOpenKodoLitePlan()
	if plan.ID != "ok-lite" || plan.ProviderID != "openkodo" || plan.Name != "Lite" {
		t.Fatalf("unexpected plan identity: %+v", plan)
	}
	if plan.MonthlyPriceUSD != 4.9 || plan.MonthlyCreditUSD != 40 || !plan.HasAPIAccess {
		t.Fatalf("unexpected plan pricing: %+v", plan)
	}
	if plan.LimitMonthlyUSD != 40 || *plan.Limit5hUSD != 4 || *plan.LimitWeeklyUSD != 10 {
		t.Fatalf("unexpected plan limits: %+v", plan)
	}
	if *plan.Limit5hPercent != 10 || *plan.LimitWeeklyPercent != 25 || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected plan percents: %+v", plan)
	}

	providers := models.DefaultProviders()
	if len(providers) != 7 || providers[2].ID != "openkodo" || providers[3].ID != "tokenharbor" || providers[4].ID != "vercel" || providers[5].ID != "opendesign" || providers[6].ID != "routerplus" {
		t.Fatalf("expected openkodo, tokenharbor, vercel, opendesign then routerplus appended to providers, got %+v", providers)
	}
	plans := models.DefaultPlans()
	if len(plans) != 8 || plans[3].ID != "ok-lite" || plans[4].ID != "th-agent" || plans[5].ID != "vc-pass" || plans[6].ID != "od-go" || plans[7].ID != "rp-pass" {
		t.Fatalf("expected ok-lite, th-agent, vc-pass, od-go then rp-pass in default plans, got %+v", plans)
	}
	for _, pl := range plans {
		if pl.ID == "ok-go" {
			t.Fatalf("DefaultPlans() must not include removed ok-go plan: %+v", plans)
		}
	}
}

func TestDefaultVercelTokenPassSeedRows(t *testing.T) {
	provider := models.DefaultVercelProvider()
	if provider.ID != "vercel" || provider.Name != "Vercel" {
		t.Fatalf("unexpected provider: %+v", provider)
	}

	pass := models.DefaultVercelTokenPassPlan()
	if pass.ID != "vc-pass" || pass.ProviderID != "vercel" || pass.Name != "Vercel Token Pass" {
		t.Fatalf("unexpected pass identity: %+v", pass)
	}
	if pass.MonthlyPriceUSD != 5 || pass.MonthlyCreditUSD != 100 || !pass.HasAPIAccess || pass.LimitMonthlyUSD != 100 {
		t.Fatalf("unexpected pass pricing/limits: %+v", pass)
	}
	if pass.Limit5hPercent == nil || *pass.Limit5hPercent != 20 || pass.Limit5hUSD != nil ||
		pass.LimitWeeklyUSD != nil || pass.LimitWeeklyPercent != nil ||
		pass.LimitMonthlyPercent == nil || *pass.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected pass window fields: %+v", pass)
	}
}

func TestDefaultOpenDesignGoSeedRows(t *testing.T) {
	provider := models.DefaultOpenDesignProvider()
	if provider.ID != "opendesign" || provider.Name != "OpenDesign" {
		t.Fatalf("unexpected provider: %+v", provider)
	}
	plan := models.DefaultOpenDesignGoPlan()
	if plan.ID != "od-go" || plan.ProviderID != "opendesign" || plan.Name != "OpenDesign Go" {
		t.Fatalf("unexpected plan identity: %+v", plan)
	}
	if plan.MonthlyPriceUSD != 10 || plan.MonthlyCreditUSD != 220 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 220 {
		t.Fatalf("unexpected plan pricing/limits: %+v", plan)
	}
	if plan.Limit5hUSD == nil || *plan.Limit5hUSD != 18 || plan.LimitWeeklyUSD == nil || *plan.LimitWeeklyUSD != 55 {
		t.Fatalf("unexpected plan dollar limits: %+v", plan)
	}
	if plan.Limit5hPercent == nil || *plan.Limit5hPercent != 8.18 || plan.LimitWeeklyPercent == nil || *plan.LimitWeeklyPercent != 25 || plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected plan percents: %+v", plan)
	}
}

func TestDefaultRouterPlusPassSeedRows(t *testing.T) {
	provider := models.DefaultRouterPlusProvider()
	if provider.ID != "routerplus" || provider.Name != "RouterPlus" {
		t.Fatalf("unexpected provider: %+v", provider)
	}
	plan := models.DefaultRouterPlusPassPlan()
	if plan.ID != "rp-pass" || plan.ProviderID != "routerplus" || plan.Name != "RouterPlus Pass" {
		t.Fatalf("unexpected plan identity: %+v", plan)
	}
	if plan.MonthlyPriceUSD != 5 || plan.MonthlyCreditUSD != 125 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 125 {
		t.Fatalf("unexpected plan pricing/limits: %+v", plan)
	}
	if plan.Limit5hUSD != nil || plan.Limit5hPercent != nil || plan.LimitWeeklyUSD != nil || plan.LimitWeeklyPercent != nil {
		t.Fatalf("unexpected 5h/weekly limits: %+v", plan)
	}
	if plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected plan percents: %+v", plan)
	}
}

func TestDefaultCommandCodeGoatSeedRows(t *testing.T) {
	plan := models.DefaultCommandCodeGoatPlan()
	if plan.ID != "cmd-goat" || plan.ProviderID != "command-code" || plan.Name != "GOAT" {
		t.Fatalf("unexpected plan identity: %+v", plan)
	}
	if plan.MonthlyPriceUSD != 10 || plan.MonthlyCreditUSD != 100 || !plan.HasAPIAccess {
		t.Fatalf("unexpected plan pricing: %+v", plan)
	}
	if plan.LimitMonthlyUSD != 100 || *plan.Limit5hUSD != 20 || *plan.LimitWeeklyUSD != 50 {
		t.Fatalf("unexpected plan limits: %+v", plan)
	}
	if *plan.Limit5hPercent != 20 || *plan.LimitWeeklyPercent != 50 || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected plan percents: %+v", plan)
	}

	plans := models.DefaultPlans()
	if len(plans) != 8 || plans[2].ID != "cmd-goat" || plans[3].ID != "ok-lite" || plans[4].ID != "th-agent" || plans[5].ID != "vc-pass" || plans[6].ID != "od-go" || plans[7].ID != "rp-pass" {
		t.Fatalf("expected cmd-goat after cmd-go, then ok-lite, th-agent, vc-pass, od-go, rp-pass, got %+v", plans)
	}
}

func TestMappingGapsJSONField(t *testing.T) {
	res := models.SyncResult{MappingGaps: []models.ModelMapGap{{Provider: "openkodo", RawID: "new-model-123"}}}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"mappingGaps":[{"provider":"openkodo","rawId":"new-model-123"}]`) {
		t.Fatalf("unexpected SyncResult JSON: %s", raw)
	}
}

func TestPricingTierJSONValues(t *testing.T) {
	for tier, want := range map[models.PricingTier]string{
		models.TierStandard: `"standard"`,
		models.TierPeak:     `"peak"`,
		models.TierOffPeak:  `"off_peak"`,
	} {
		raw, err := json.Marshal(models.ModelPricing{ProviderID: "opencode", ModelID: "m1", Tier: tier})
		if err != nil {
			t.Fatalf("marshal tier %q: %v", tier, err)
		}
		if !strings.Contains(string(raw), `"tier":`+want) {
			t.Fatalf("tier %q marshalled as %s, want %s", tier, raw, want)
		}
	}
}
