package crawl

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"plancomparison/models"
)

// OpenKodoBuildInput provides the raw public API payloads for OpenKodo Lite parsing.
type OpenKodoBuildInput struct {
	ModelsJSON []byte
	PlansJSON  []byte
	FetchedAt  time.Time
	SourceURL  string
}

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
	case "deepseek-v4-pro-0813":
		return "deepseek-v4-pro"
	case "deepseek-v4.1-flash-1017":
		return "deepseek-v4.1-flash"
	default:
		return code
	}
}

// BuildOpenKodoProviderData parses OpenKodo's public models/plans payloads into Lite models,
// pricing rows, and script-exact request estimates.
func BuildOpenKodoProviderData(input OpenKodoBuildInput) (models.ProviderSyncData, error) {
	var modelsPayload okModelsPayload
	if err := json.Unmarshal(input.ModelsJSON, &modelsPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo models: %w", err)
	}
	var plansPayload okPlansPayload
	if err := json.Unmarshal(input.PlansJSON, &plansPayload); err != nil {
		return models.ProviderSyncData{}, fmt.Errorf("parse openkodo plans: %w", err)
	}

	var lite *okPlan
	for i := range plansPayload.Plans {
		if plansPayload.Plans[i].Code == "lite" {
			lite = &plansPayload.Plans[i]
			break
		}
	}
	allowances := plansPayload.ModelAllowances["lite"]
	if lite == nil || len(allowances) == 0 {
		return models.ProviderSyncData{}, ErrEmptyCrawlResult
	}

	sourceURL := strings.TrimSpace(input.SourceURL)
	if sourceURL == "" {
		sourceURL = OpenKodoPricingURL
	}
	fetchedAt := input.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()

	provider := models.DefaultOpenKodoProvider()
	plan := models.DefaultOpenKodoLitePlan()

	var outModels []models.AIModel
	var pricing []models.ModelPricing
	var estimates []models.PlanModelEstimate

	for _, m := range modelsPayload.Models {
		allowance, ok := allowances[m.Code]
		if !ok || m.Kind != "chat" || !m.IsActive || m.ComingSoon {
			continue
		}
		bareID := bareOpenKodoID(m.Code)

		aiModel := models.AIModel{
			ID:                bareID,
			Name:              m.Name,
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

		stdIn := okStdMicros(m.OffpeakInputMicros, m.InputMicros)
		stdOut := okStdMicros(m.OffpeakOutputMicros, m.OutputMicros)
		stdCache := okStdMicros(m.OffpeakCachedMicros, m.CachedInputMicros)
		stdRow := models.ModelPricing{
			ProviderID: provider.ID,
			ModelID:    bareID,
			Tier:       "standard",
			Input:      float64(stdIn) / 1e6,
			Output:     float64(stdOut) / 1e6,
			CacheRead:  float64(stdCache) / 1e6,
		}
		if m.CacheWriteMicros > 0 {
			cacheWrite := float64(m.CacheWriteMicros) / 1e6
			stdRow.CacheWrite = &cacheWrite
		}
		pricing = append(pricing, stdRow)

		if m.OffpeakInputMicros != 0 || m.OffpeakOutputMicros != 0 || m.OffpeakCachedMicros != 0 {
			peakRow := models.ModelPricing{
				ProviderID: provider.ID,
				ModelID:    bareID,
				Tier:       "peak",
				Input:      float64(m.InputMicros) / 1e6,
				Output:     float64(m.OutputMicros) / 1e6,
				CacheRead:  float64(m.CachedInputMicros) / 1e6,
			}
			if m.CacheWriteMicros > 0 {
				cacheWrite := float64(m.CacheWriteMicros) / 1e6
				peakRow.CacheWrite = &cacheWrite
			}
			pricing = append(pricing, peakRow)
		}

		cost := okCostMicros(m)
		month := float64(okRequestsWe(allowance, cost))
		h5 := float64(okRequestsWe(min(lite.CreditsPer5hMicros, allowance), cost))
		week := float64(okRequestsWe(min(lite.CreditsPerWeekMicros, allowance), cost))
		src := sourceURL
		tsCopy := ts
		estimates = append(estimates, models.PlanModelEstimate{
			PlanID:            plan.ID,
			ModelID:           bareID,
			MonthlyCreditsUSD: float64(allowance) / 1e6,
			EstPer5h:          &h5,
			EstPerWeek:        &week,
			EstPerMonth:       &month,
			SourceURL:         &src,
			FetchedAt:         &tsCopy,
		})
	}

	if len(outModels) == 0 {
		return models.ProviderSyncData{}, ErrEmptyCrawlResult
	}

	return models.ProviderSyncData{
		Provider:   provider,
		Plans:      []models.Plan{plan},
		Models:     outModels,
		Pricing:    pricing,
		PlanModels: estimates,
	}, nil
}
