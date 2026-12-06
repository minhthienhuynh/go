package crawl

import (
	"errors"
	"math"
	"strings"
	"time"

	"plancomparison/models"
)

// ErrEmptyCrawlResult indicates that a crawl yielded zero valid paid models or plan rows.
var ErrEmptyCrawlResult = errors.New("crawl: empty crawl result")

// BuildInput provides the raw payloads and metadata needed to construct a DatabasePayload.
type BuildInput struct {
	OpenCodeAPI         []byte
	OpenCodeConsoleHTML string
	AALeaderboardHTML   string
	ModelsDevJSON       []byte
	FetchedAt           time.Time
	SourceURL           string
}

// BuildOpenCodeDatabase parses, joins, and enriches the OpenCode Go dataset.
func BuildOpenCodeDatabase(input BuildInput) (models.DatabasePayload, error) {
	apiRes, err := ParseOpenCodeAPI(input.OpenCodeAPI)
	if err != nil {
		return models.DatabasePayload{}, err
	}
	if len(apiRes.Models) == 0 {
		return models.DatabasePayload{}, ErrEmptyCrawlResult
	}

	sourceURL := strings.TrimSpace(input.SourceURL)
	if sourceURL == "" {
		sourceURL = OpenCodeConsoleURL
	}
	fetchedAt := input.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	tsCopy := fetchedAt.UTC()

	consoleRows := ParseOpenCodeConsoleHTML(input.OpenCodeConsoleHTML)
	consoleByName := make(map[string]OpenCodeEstimateRow, len(consoleRows))
	for _, row := range consoleRows {
		key := MatchName(row.Name)
		if key == "" {
			continue
		}
		if _, exists := consoleByName[key]; !exists {
			consoleByName[key] = row
		}
	}

	aaEntries := ParseLeaderboardIntel(input.AALeaderboardHTML)
	mdIdx := IndexModelsDev(input.ModelsDevJSON)

	plans := models.DefaultPlans()
	modelsRows := make([]models.AIModel, 0, len(apiRes.Models))
	seenModels := make(map[string]bool, len(apiRes.Models))
	planModels := make([]models.PlanModelEstimate, 0, len(apiRes.Models)*len(plans))

	for _, model := range apiRes.Models {
		if seenModels[model.ID] {
			continue
		}
		consoleRow, ok := consoleByName[MatchName(model.Name)]
		if !ok {
			continue
		}

		modelLimits := apiRes.MonthlyLimits[model.ID]
		var appendedModel bool
		for _, plan := range plans {
			budget, hasLimit := modelLimits[plan.ID]
			est, hasConsole := consoleRow.ByPlan[plan.ID]
			if !hasLimit && !hasConsole {
				continue
			}
			if !hasLimit || !(budget > 0) {
				budget = plan.MonthlyCreditUSD
			}

			est5h, estWeek, estMonth := est.Per5h, est.PerWeek, est.PerMonth
			if !validEstimateSet(est5h, estWeek, estMonth) {
				est5h, estWeek, estMonth = nil, nil, nil
			}

			srcCopy := sourceURL
			planModels = append(planModels, models.PlanModelEstimate{
				PlanID:            plan.ID,
				ModelID:           model.ID,
				MonthlyCreditsUSD: budget,
				EstPer5h:          est5h,
				EstPerWeek:        estWeek,
				EstPerMonth:       estMonth,
				SourceURL:         &srcCopy,
				FetchedAt:         &tsCopy,
			})
			appendedModel = true
		}
		if !appendedModel {
			continue
		}
		seenModels[model.ID] = true

		if model.IntelligenceIndex == nil {
			if score := ScoreFromLeaderboard(aaEntries, model.ID, model.Name); score != nil {
				model.IntelligenceIndex = score
			}
		}
		if model.ReleaseDate == nil {
			if date := ModelsDevReleaseDate(mdIdx, model.Slug, model.Name, model.ID); date != nil {
				model.ReleaseDate = date
			}
		}
		modelsRows = append(modelsRows, model)
	}

	if len(modelsRows) == 0 || len(planModels) == 0 {
		return models.DatabasePayload{}, ErrEmptyCrawlResult
	}

	pricing := dedupePricing(apiRes.Pricing, seenModels)

	return models.DatabasePayload{
		Providers:  []models.Provider{models.DefaultProvider()},
		Plans:      plans,
		Models:     modelsRows,
		Pricing:    pricing,
		PlanModels: planModels,
	}, nil
}

func validEstimateSet(per5h, perWeek, perMonth *float64) bool {
	return isPositiveFinite(per5h) && isPositiveFinite(perWeek) && isPositiveFinite(perMonth)
}

func isPositiveFinite(v *float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v > 0
}

func dedupePricing(rows []models.ModelPricing, validModels map[string]bool) []models.ModelPricing {
	out := make([]models.ModelPricing, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if !validModels[r.ModelID] {
			continue
		}
		key := r.ProviderID + ":" + r.ModelID + ":" + r.Tier
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}
