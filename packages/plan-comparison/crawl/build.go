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

// ProviderSyncData holds a single provider's normalized plans, models, pricing, and estimates.
type ProviderSyncData struct {
	Provider   models.Provider
	Plans      []models.Plan
	Models     []models.AIModel
	Pricing    []models.ModelPricing
	PlanModels []models.PlanModelEstimate
}

// DatabasePayload wraps ProviderSyncData into a models.DatabasePayload for storage.
func (d ProviderSyncData) DatabasePayload() models.DatabasePayload {
	return models.DatabasePayload{
		Providers:  []models.Provider{d.Provider},
		Plans:      d.Plans,
		Models:     d.Models,
		Pricing:    d.Pricing,
		PlanModels: d.PlanModels,
	}
}

// CommandCodeBuildInput provides the raw HTML and timestamp for Command Code Go parsing.
type CommandCodeBuildInput struct {
	CommandCodeGoHTML string
	FetchedAt         time.Time
	SourceURL         string
}

// BuildOpenCodeDatabase parses, joins, and enriches the OpenCode Go dataset.
func BuildOpenCodeDatabase(input BuildInput) (models.DatabasePayload, error) {
	data, err := BuildOpenCodeProviderData(input)
	if err != nil {
		return models.DatabasePayload{}, err
	}
	enriched := EnrichProviderModels(data, ParseLeaderboardIntel(input.AALeaderboardHTML), IndexModelsDev(input.ModelsDevJSON))
	return enriched.DatabasePayload(), nil
}

// BuildOpenCodeProviderData parses and joins OpenCode API and Console HTML into a ProviderSyncData.
func BuildOpenCodeProviderData(input BuildInput) (ProviderSyncData, error) {
	apiRes, err := ParseOpenCodeAPI(input.OpenCodeAPI)
	if err != nil {
		return ProviderSyncData{}, err
	}
	if len(apiRes.Models) == 0 {
		return ProviderSyncData{}, ErrEmptyCrawlResult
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

	plans := []models.Plan{models.DefaultPlan(), models.DefaultGoPlusPlan()}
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
		modelsRows = append(modelsRows, model)
	}

	if len(modelsRows) == 0 || len(planModels) == 0 {
		return ProviderSyncData{}, ErrEmptyCrawlResult
	}

	pricing := dedupePricing(apiRes.Pricing, seenModels)

	return ProviderSyncData{
		Provider:   models.DefaultProvider(),
		Plans:      plans,
		Models:     modelsRows,
		Pricing:    pricing,
		PlanModels: planModels,
	}, nil
}

// BuildCommandCodeProviderData parses Command Code's Go documentation HTML into ProviderSyncData.
func BuildCommandCodeProviderData(input CommandCodeBuildInput) (ProviderSyncData, error) {
	fetchedAt := input.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	res, err := ParseCommandCodeGo(input.CommandCodeGoHTML, fetchedAt.UTC(), input.SourceURL)
	if err != nil {
		return ProviderSyncData{}, err
	}
	return ProviderSyncData{
		Provider:   models.DefaultCommandCodeProvider(),
		Plans:      []models.Plan{models.DefaultCommandCodeGoPlan()},
		Models:     res.Models,
		Pricing:    res.Pricing,
		PlanModels: res.Estimates,
	}, nil
}

// EnrichProviderModels enriches each model's IntelligenceIndex (from AA v5) and
// ReleaseDate (override map then models.dev when nil).
func EnrichProviderModels(data ProviderSyncData, aaEntries []AAIntelEntry, mdIdx ModelsDevIndex) ProviderSyncData {
	if len(data.Models) == 0 {
		return data
	}
	enriched := make([]models.AIModel, len(data.Models))
	copy(enriched, data.Models)
	for i := range enriched {
		if len(aaEntries) > 0 {
			if score := ScoreFromLeaderboard(aaEntries, enriched[i].ID, enriched[i].Name); score != nil {
				enriched[i].IntelligenceIndex = score
			}
		}
		if enriched[i].ReleaseDate == nil {
			if date := LookupReleaseDateOverride(enriched[i].ID); date != nil {
				enriched[i].ReleaseDate = date
			} else if date := ModelsDevReleaseDate(mdIdx, enriched[i].ID, enriched[i].Name); date != nil {
				enriched[i].ReleaseDate = date
			}
		}
	}
	data.Models = enriched
	return data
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
