package opencode

import (
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// buildProviderData parses the inference API payload into provider sync data,
// computing per-plan request estimates from the API rates.
func buildProviderData(apiJSON []byte, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	apiRes, err := ParseOpenCodeAPI(apiJSON)
	if err != nil {
		return models.ProviderSyncData{}, err
	}

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = crawl.OpenCodeAPIURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	tsCopy := fetchedAt.UTC()

	plans := []models.Plan{models.DefaultPlan()}
	modelsRows := make([]models.AIModel, 0, len(apiRes.Models))
	seenModels := make(map[string]bool, len(apiRes.Models))
	planModels := make([]models.PlanModelEstimate, 0, len(apiRes.Models)*len(plans))

	for _, model := range apiRes.Models {
		if seenModels[model.ID] {
			continue
		}
		rates, ok := apiRes.BaseRates[model.ID]
		if !ok {
			continue
		}
		modelLimits := apiRes.MonthlyLimits[model.ID]
		goUsage := modelLimits["oc-go"]
		var goReqPtr *float64
		if goReq, hasGoReq := apiRes.GoRequests[model.ID]; hasGoReq {
			v := goReq
			goReqPtr = &v
		}

		var appendedModel bool
		for _, plan := range plans {
			budget, hasLimit := modelLimits[plan.ID]
			if !hasLimit || !(budget > 0) {
				continue
			}
			per5h, perWeek, perMonth := planEstimate(rates.APIID, rates, plan.ID, budget, goUsage, goReqPtr)
			if per5h == nil {
				continue
			}
			srcCopy := sourceURL
			planModels = append(planModels, models.PlanModelEstimate{
				PlanID:            plan.ID,
				ModelID:           model.ID,
				MonthlyCreditsUSD: budget,
				EstPer5h:          per5h,
				EstPerWeek:        perWeek,
				EstPerMonth:       perMonth,
				SourceURL:         &srcCopy,
				FetchedAt:         &tsCopy,
			})
			appendedModel = true
		}
		if !appendedModel {
			continue
		}
		seenModels[model.ID] = true
		modelsRows = append(modelsRows, model)
	}

	if len(modelsRows) == 0 || len(planModels) == 0 {
		return models.ProviderSyncData{}, crawl.ErrEmptyCrawlResult
	}

	pricing := dedupePricing(apiRes.Pricing, seenModels)

	return models.ProviderSyncData{
		Provider:    models.DefaultProvider(),
		Plans:       plans,
		Models:      modelsRows,
		Pricing:     pricing,
		PlanModels:  planModels,
		MappingGaps: apiRes.MappingGaps,
	}, nil
}

func dedupePricing(rows []models.ModelPricing, validModels map[string]bool) []models.ModelPricing {
	out := make([]models.ModelPricing, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if !validModels[r.ModelID] {
			continue
		}
		key := r.ProviderID + ":" + r.ModelID + ":" + string(r.Tier)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}
