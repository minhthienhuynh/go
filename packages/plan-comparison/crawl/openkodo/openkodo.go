package openkodo

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/modelmap"
	"plancomparison/models"
)

type okModel struct {
	Code                string   `json:"code"`
	Name                string   `json:"name"`
	Kind                string   `json:"kind"`
	IsActive            bool     `json:"is_active"`
	ComingSoon          bool     `json:"coming_soon"`
	Provider            string   `json:"provider"`
	ContextWindow       int64    `json:"context_window"`
	MaxOutput           int64    `json:"max_output"`
	Capabilities        []string `json:"capabilities"`
	InputMicros         int64    `json:"input_price_micros_per_mtok"`
	OutputMicros        int64    `json:"output_price_micros_per_mtok"`
	CachedInputMicros   int64    `json:"cached_input_price_micros_per_mtok"`
	CacheWriteMicros    int64    `json:"cache_write_price_micros_per_mtok"`
	OffpeakInputMicros  int64    `json:"offpeak_input_price_micros_per_mtok"`
	OffpeakOutputMicros int64    `json:"offpeak_output_price_micros_per_mtok"`
	OffpeakCachedMicros int64    `json:"offpeak_cached_input_price_micros_per_mtok"`
}

// deepSeekPeakWindows is OpenKodo's published DeepSeek peak schedule
// (Mon–Fri 01:00–04:00 & 06:00–10:00 UTC; other times, incl. Chinese public
// holidays, are off-peak). The holiday caveat is display-only.
var deepSeekPeakWindows = []models.PricingWindow{
	{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
	{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
}

const deepSeekPeakSchedule = "Mon–Fri 01:00–04:00 & 06:00–10:00 UTC; CN holidays off-peak"

type okModelsPayload struct {
	Models []okModel `json:"models"`
}

type okPlan struct {
	Code                  string `json:"code"`
	PriceCents            int64  `json:"price_cents"`
	IncludedCreditsMicros int64  `json:"included_credits_micros"`
	CreditsPer5hMicros    int64  `json:"credits_per_5h_micros"`
	CreditsPerWeekMicros  int64  `json:"credits_per_week_micros"`
}

type okModelRequest struct {
	FiveHour int64 `json:"five_hour"`
	Monthly  int64 `json:"monthly"`
}

type okPlansPayload struct {
	Plans           []okPlan                             `json:"plans"`
	ModelAllowances map[string]map[string]int64          `json:"model_allowances"`
	ModelRequests   map[string]map[string]okModelRequest `json:"model_requests"`
}

func okStdMicros(offpeak, base int64) int64 {
	if offpeak != 0 {
		return offpeak
	}
	return base
}

func okCostMicros(m okModel) int64 {
	in := okStdMicros(m.OffpeakInputMicros, m.InputMicros)
	out := okStdMicros(m.OffpeakOutputMicros, m.OutputMicros)
	cache := okStdMicros(m.OffpeakCachedMicros, m.CachedInputMicros)
	return int64(math.Round(float64(10000*in+90000*cache+500*out) / 1e6))
}

func okWindowPercent(part, total float64) float64 {
	return math.Round(part/total*10000) / 100
}

func bareOpenKodoID(code string) string {
	return modelmap.Canonical("openkodo", code)
}

func okFail(format string, args ...any) error {
	return fmt.Errorf("openkodo: %s: %w", fmt.Sprintf(format, args...), crawl.ErrEmptyCrawlResult)
}

func okMicrosPtr(micros int64) *float64 {
	if micros <= 0 {
		return nil
	}
	v := float64(micros) / 1e6
	return &v
}

// buildProviderData parses OpenKodo's public models/plans payloads into Lite
// models, pricing rows, and API model_requests estimates. Other plans (such as
// go/pro) are ignored.
func buildProviderData(modelsJSON []byte, plansJSON []byte, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	var modelsPayload okModelsPayload
	if err := json.Unmarshal(modelsJSON, &modelsPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo models: %w", err)
	}
	var plansPayload okPlansPayload
	if err := json.Unmarshal(plansJSON, &plansPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo plans: %w", err)
	}

	var litePayload okPlan
	liteCount := 0
	for _, p := range plansPayload.Plans {
		if p.Code == "lite" {
			liteCount++
			litePayload = p
		}
	}
	if liteCount != 1 {
		return models.ProviderSyncData{}, okFail("want exactly one lite plan, got %d", liteCount)
	}
	if litePayload.PriceCents <= 0 {
		return models.ProviderSyncData{}, okFail("lite price_cents must be positive")
	}
	if litePayload.IncludedCreditsMicros <= 0 {
		return models.ProviderSyncData{}, okFail("lite included_credits_micros must be positive")
	}
	if litePayload.CreditsPer5hMicros <= 0 {
		return models.ProviderSyncData{}, okFail("lite credits_per_5h_micros must be positive")
	}
	if litePayload.CreditsPerWeekMicros <= 0 {
		return models.ProviderSyncData{}, okFail("lite credits_per_week_micros must be positive")
	}

	liteAllowances := plansPayload.ModelAllowances["lite"]
	if len(liteAllowances) == 0 {
		return models.ProviderSyncData{}, okFail("missing or empty lite allowances")
	}
	liteModelRequests := plansPayload.ModelRequests["lite"]
	if len(liteModelRequests) == 0 {
		return models.ProviderSyncData{}, okFail("missing or empty lite model_requests")
	}
	required := make(map[string]struct{}, len(liteAllowances))
	for code, allowance := range liteAllowances {
		if allowance <= 0 {
			return models.ProviderSyncData{}, okFail("lite allowance for %q must be positive", code)
		}
		mr, ok := liteModelRequests[code]
		if !ok || mr.FiveHour <= 0 || mr.Monthly <= 0 {
			return models.ProviderSyncData{}, okFail("lite model %q missing positive model_requests estimate", code)
		}
		required[code] = struct{}{}
	}

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = crawl.OpenKodoPricingURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()

	provider := models.DefaultOpenKodoProvider()
	litePlan := models.DefaultOpenKodoLitePlan()
	monthlyPool := float64(litePayload.IncludedCreditsMicros) / 1e6
	limit5h := float64(litePayload.CreditsPer5hMicros) / 1e6
	limitWeekly := float64(litePayload.CreditsPerWeekMicros) / 1e6
	p5h := okWindowPercent(limit5h, monthlyPool)
	pWeekly := okWindowPercent(limitWeekly, monthlyPool)
	litePlan.MonthlyPriceUSD = float64(litePayload.PriceCents) / 100
	litePlan.MonthlyCreditUSD = monthlyPool
	litePlan.Limit5hUSD = &limit5h
	litePlan.LimitWeeklyUSD = &limitWeekly
	litePlan.LimitMonthlyUSD = monthlyPool
	litePlan.Limit5hPercent = &p5h
	litePlan.LimitWeeklyPercent = &pWeekly

	type resolvedModel struct {
		code string
		id   string
	}
	var outModels []models.AIModel
	var pricing []models.ModelPricing
	var resolved []resolvedModel
	var gaps []models.ModelMapGap
	seen := make(map[string]bool, len(required))
	canonicalOwner := make(map[string]string, len(required))

	for _, m := range modelsPayload.Models {
		if _, ok := required[m.Code]; !ok {
			continue
		}
		if seen[m.Code] {
			return models.ProviderSyncData{}, okFail("duplicate required model %q", m.Code)
		}
		seen[m.Code] = true

		if m.Kind != "chat" {
			return models.ProviderSyncData{}, okFail("model %q kind = %q, want chat", m.Code, m.Kind)
		}
		if !m.IsActive {
			return models.ProviderSyncData{}, okFail("model %q is not active", m.Code)
		}
		if m.ComingSoon {
			return models.ProviderSyncData{}, okFail("model %q is coming soon", m.Code)
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			return models.ProviderSyncData{}, okFail("model %q has empty name", m.Code)
		}

		bareID := bareOpenKodoID(m.Code)
		if !modelmap.IsMapped("openkodo", m.Code) {
			gaps = append(gaps, models.ModelMapGap{Provider: "openkodo", RawID: m.Code})
		}
		if owner, exists := canonicalOwner[bareID]; exists {
			return models.ProviderSyncData{}, okFail("models %q and %q map to the same canonical ID %q", owner, m.Code, bareID)
		}
		canonicalOwner[bareID] = m.Code

		stdIn := okStdMicros(m.OffpeakInputMicros, m.InputMicros)
		stdOut := okStdMicros(m.OffpeakOutputMicros, m.OutputMicros)
		stdCache := okStdMicros(m.OffpeakCachedMicros, m.CachedInputMicros)
		if stdIn <= 0 {
			return models.ProviderSyncData{}, okFail("model %q standard input price must be positive", m.Code)
		}
		if stdOut <= 0 {
			return models.ProviderSyncData{}, okFail("model %q standard output price must be positive", m.Code)
		}
		if stdCache <= 0 {
			return models.ProviderSyncData{}, okFail("model %q standard cached input price must be positive", m.Code)
		}
		if m.CacheWriteMicros < 0 {
			return models.ProviderSyncData{}, okFail("model %q cache write price must be non-negative", m.Code)
		}
		cost := okCostMicros(m)
		if cost <= 0 {
			return models.ProviderSyncData{}, okFail("model %q computed cost must be positive", m.Code)
		}

		peakNeeded := stdIn != m.InputMicros || stdOut != m.OutputMicros || stdCache != m.CachedInputMicros
		if peakNeeded && (m.InputMicros <= 0 || m.OutputMicros <= 0 || m.CachedInputMicros <= 0) {
			return models.ProviderSyncData{}, okFail("model %q base prices must be positive for peak pricing", m.Code)
		}

		aiModel := models.AIModel{
			ID:                bareID,
			Slug:              models.SlugFromCanonicalID(bareID),
			Name:              name,
			SupportsText:      true,
			SupportsVision:    slices.Contains(m.Capabilities, "vision"),
			SupportsReasoning: slices.Contains(m.Capabilities, "reasoning"),
		}
		if m.ContextWindow > 0 {
			ctxWin := m.ContextWindow
			aiModel.ContextWindow = &ctxWin
		}
		if m.MaxOutput > 0 {
			outLim := m.MaxOutput
			aiModel.OutputLimit = &outLim
		}
		outModels = append(outModels, aiModel)

		stdRow := models.ModelPricing{
			ProviderID: provider.ID,
			ModelID:    bareID,
			Tier:       models.TierStandard,
			Input:      float64(stdIn) / 1e6,
			Output:     float64(stdOut) / 1e6,
			CacheRead:  float64(stdCache) / 1e6,
			CacheWrite: okMicrosPtr(m.CacheWriteMicros),
		}
		pricing = append(pricing, stdRow)

		if peakNeeded {
			peakRow := models.ModelPricing{
				ProviderID: provider.ID,
				ModelID:    bareID,
				Tier:       models.TierPeak,
				Input:      float64(m.InputMicros) / 1e6,
				Output:     float64(m.OutputMicros) / 1e6,
				CacheRead:  float64(m.CachedInputMicros) / 1e6,
				CacheWrite: okMicrosPtr(m.CacheWriteMicros),
			}
			if strings.HasPrefix(bareID, "deepseek") {
				peakRow.PeakWindows = models.NewPeakWindows(deepSeekPeakWindows)
				schedule := deepSeekPeakSchedule
				peakRow.PeakSchedule = &schedule
			}
			pricing = append(pricing, peakRow)
		}

		resolved = append(resolved, resolvedModel{code: m.Code, id: bareID})
	}

	for code := range required {
		if !seen[code] {
			return models.ProviderSyncData{}, okFail("missing required model %q", code)
		}
	}

	// OpenKodo publishes per-model request estimates (five_hour, monthly) in
	// model_requests; its own UI uses these directly rather than recomputing.
	// OpenKodo publishes no weekly request estimate, so EstPerWeek stays nil.
	var estimates []models.PlanModelEstimate
	for _, r := range resolved {
		allowance := liteAllowances[r.code]
		mr := liteModelRequests[r.code]
		h5 := float64(mr.FiveHour)
		month := float64(mr.Monthly)
		src := sourceURL
		tsCopy := ts
		estimates = append(estimates, models.PlanModelEstimate{
			PlanID:            litePlan.ID,
			ModelID:           r.id,
			MonthlyCreditsUSD: float64(allowance) / 1e6,
			EstPer5h:          &h5,
			EstPerMonth:       &month,
			SourceURL:         &src,
			FetchedAt:         &tsCopy,
		})
	}

	return models.ProviderSyncData{
		Provider:    provider,
		Plans:       []models.Plan{litePlan},
		Models:      outModels,
		Pricing:     pricing,
		PlanModels:  estimates,
		MappingGaps: gaps,
	}, nil
}
