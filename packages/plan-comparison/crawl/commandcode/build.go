package commandcode

import (
	"time"

	"plancomparison/models"
)

// buildProviderData parses Command Code's Go and GOAT documentation HTML
// into models.ProviderSyncData. The GOAT plan is included only when its
// estimates table parses; otherwise the payload degrades to Go-only.
func buildProviderData(goHTML, goatHTML string, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	res, err := ParseCommandCodeGo(goHTML, fetchedAt.UTC(), sourceURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}

	plans := []models.Plan{models.DefaultCommandCodeGoPlan()}
	outModels, pricing, estimates := res.Models, res.Pricing, res.Estimates
	// On degrade this replaces all command-code pricing with the Go-only set
	// (GOAT-only pricing rows flicker until the next healthy sync); stored
	// cmd-goat estimates are untouched because replacement is per-plan.
	if goatModels, goatPricing, goatEstimates, ok := parseGoatPlan(goHTML, goatHTML, fetchedAt.UTC()); ok {
		plans = append(plans, models.DefaultCommandCodeGoatPlan())
		outModels, pricing = goatModels, goatPricing
		estimates = append(estimates, goatEstimates...)
	}

	return models.ProviderSyncData{
		Provider:   models.DefaultCommandCodeProvider(),
		Plans:      plans,
		Models:     outModels,
		Pricing:    pricing,
		PlanModels: estimates,
	}, nil
}

func buildCCEstimate(
	planID, modelID string,
	monthlyCreditsUSD, inTok, outTok, cacheTok float64,
	rates costTriple,
	fiveHourFrac, weeklyFrac float64,
	sourceURL string,
	fetchedAt time.Time,
) models.PlanModelEstimate {
	costPerReq := (inTok*rates.input + outTok*rates.output + cacheTok*rates.cacheRead) / 1e6
	var est5h, estWeek, estMonth *float64
	if costPerReq > 0 {
		exactMonth := monthlyCreditsUSD / costPerReq
		m := round3(exactMonth)
		w := round3(exactMonth * weeklyFrac)
		h := round3(exactMonth * fiveHourFrac)
		est5h = &h
		estWeek = &w
		estMonth = &m
	}
	src := sourceURL
	ts := fetchedAt
	return models.PlanModelEstimate{
		PlanID:            planID,
		ModelID:           modelID,
		MonthlyCreditsUSD: monthlyCreditsUSD,
		EstPer5h:          est5h,
		EstPerWeek:        estWeek,
		EstPerMonth:       estMonth,
		SourceURL:         &src,
		FetchedAt:         &ts,
	}
}
