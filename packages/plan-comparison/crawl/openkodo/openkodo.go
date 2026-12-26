package openkodo

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"plancomparison/crawl"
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

type okPlansPayload struct {
	Plans           []okPlan                    `json:"plans"`
	ModelAllowances map[string]map[string]int64 `json:"model_allowances"`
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

func okWeTruncate2Sig(t int64) int64 {
	if t < 100 {
		return t
	}
	digits := 0
	for n := t; n > 0; n /= 10 {
		digits++
	}
	f := int64(1)
	for range digits - 2 {
		f *= 10
	}
	return t / f * f
}

func okRequestsWe(allowanceMicros, costMicros int64) int64 {
	if allowanceMicros <= 0 || costMicros <= 0 {
		return 0
	}
	return okWeTruncate2Sig(allowanceMicros / costMicros)
}

func bareOpenKodoID(code string) string {
	switch code {
	case "MiniMax-M4":
		return "minimax-m4"
	case "claude-haiku-5-5":
		return "claude-haiku-5.5"
	case "deepseek-v4.1-flash-economy-1214":
		return "deepseek-v4.1-flash-eco"
	case "deepseek-v4-pro-0813":
		return "deepseek-v4-pro"
	case "tencent/hy4.1-flash":
		return "hy4.1-flash"
	default:
		return code
	}
}

var openKodoShortNames = map[string]string{
	"deepseek-v4.1-flash-economy-1214": "DeepSeek V4.1 Flash Eco 1214",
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

// buildProviderData parses OpenKodo's public models/plans payloads into Lite/Go
// models, pricing rows, and script-exact request estimates.
func buildProviderData(modelsJSON []byte, plansJSON []byte, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	var modelsPayload okModelsPayload
	if err := json.Unmarshal(modelsJSON, &modelsPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo models: %w", err)
	}
	var plansPayload okPlansPayload
	if err := json.Unmarshal(plansJSON, &plansPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo plans: %w", err)
	}

	var litePayload, goPayload okPlan
	liteCount, goCount := 0, 0
	for _, p := range plansPayload.Plans {
		switch p.Code {
		case "lite":
			liteCount++
			litePayload = p
		case "go":
			goCount++
			goPayload = p
		}
	}
	if liteCount != 1 {
		return models.ProviderSyncData{}, okFail("want exactly one lite plan, got %d", liteCount)
	}
	if goCount != 1 {
		return models.ProviderSyncData{}, okFail("want exactly one go plan, got %d", goCount)
	}
	for _, p := range []okPlan{litePayload, goPayload} {
		if p.PriceCents <= 0 {
			return models.ProviderSyncData{}, okFail("%s price_cents must be positive", p.Code)
		}
		if p.IncludedCreditsMicros <= 0 {
			return models.ProviderSyncData{}, okFail("%s included_credits_micros must be positive", p.Code)
		}
		if p.CreditsPer5hMicros <= 0 {
			return models.ProviderSyncData{}, okFail("%s credits_per_5h_micros must be positive", p.Code)
		}
		if p.CreditsPerWeekMicros <= 0 {
			return models.ProviderSyncData{}, okFail("%s credits_per_week_micros must be positive", p.Code)
		}
	}

	liteAllowances := plansPayload.ModelAllowances["lite"]
	goAllowances := plansPayload.ModelAllowances["go"]
	if len(liteAllowances) == 0 {
		return models.ProviderSyncData{}, okFail("missing or empty lite allowances")
	}
	if len(goAllowances) == 0 {
		return models.ProviderSyncData{}, okFail("missing or empty go allowances")
	}
	required := make(map[string]struct{}, len(liteAllowances)+len(goAllowances))
	for code, allowance := range liteAllowances {
		if allowance <= 0 {
			return models.ProviderSyncData{}, okFail("lite allowance for %q must be positive", code)
		}
		required[code] = struct{}{}
	}
	for code, allowance := range goAllowances {
		if allowance <= 0 {
			return models.ProviderSyncData{}, okFail("go allowance for %q must be positive", code)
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
	goPlan := models.DefaultOpenKodoGoPlan()

	type resolvedModel struct {
		code string
		id   string
		cost int64
	}
	var outModels []models.AIModel
	var pricing []models.ModelPricing
	var resolved []resolvedModel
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
		if shortName, ok := openKodoShortNames[m.Code]; ok {
			name = shortName
		}

		bareID := bareOpenKodoID(m.Code)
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

		resolved = append(resolved, resolvedModel{code: m.Code, id: bareID, cost: cost})
	}

	for code := range required {
		if !seen[code] {
			return models.ProviderSyncData{}, okFail("missing required model %q", code)
		}
	}

	type planEstimates struct {
		planID     string
		payload    okPlan
		allowances map[string]int64
	}
	var estimates []models.PlanModelEstimate
	for _, pe := range []planEstimates{
		{planID: litePlan.ID, payload: litePayload, allowances: liteAllowances},
		{planID: goPlan.ID, payload: goPayload, allowances: goAllowances},
	} {
		for _, r := range resolved {
			allowance, ok := pe.allowances[r.code]
			if !ok {
				continue
			}
			month := float64(okRequestsWe(allowance, r.cost))
			h5 := float64(okRequestsWe(min(pe.payload.CreditsPer5hMicros, allowance), r.cost))
			week := float64(okRequestsWe(min(pe.payload.CreditsPerWeekMicros, allowance), r.cost))
			src := sourceURL
			tsCopy := ts
			estimates = append(estimates, models.PlanModelEstimate{
				PlanID:            pe.planID,
				ModelID:           r.id,
				MonthlyCreditsUSD: float64(allowance) / 1e6,
				EstPer5h:          &h5,
				EstPerWeek:        &week,
				EstPerMonth:       &month,
				SourceURL:         &src,
				FetchedAt:         &tsCopy,
			})
		}
	}

	return models.ProviderSyncData{
		Provider:   provider,
		Plans:      []models.Plan{litePlan, goPlan},
		Models:     outModels,
		Pricing:    pricing,
		PlanModels: estimates,
	}, nil
}
