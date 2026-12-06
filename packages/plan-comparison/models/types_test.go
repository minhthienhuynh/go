package models_test

import (
	"encoding/json"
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
	for _, omitted := range []string{"limit_5h_usd", "limit_weekly_usd", "limit_5h_percent", "limit_weekly_percent", "limit_monthly_percent", "weekly_window_days"} {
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
	vendor := "DeepSeek"
	family := "deepseek"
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
			Slug:              "deepseek-v4-1-flash",
			Name:              "DeepSeek V4.1 Flash",
			Vendor:            &vendor,
			Family:            &family,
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
