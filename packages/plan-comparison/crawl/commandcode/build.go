package commandcode

import (
	"time"

	"plancomparison/models"
)

// buildProviderData parses Command Code's Go documentation HTML into models.ProviderSyncData.
func buildProviderData(htmlStr string, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	res, err := ParseCommandCodeGo(htmlStr, fetchedAt.UTC(), sourceURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return models.ProviderSyncData{
		Provider:   models.DefaultCommandCodeProvider(),
		Plans:      []models.Plan{models.DefaultCommandCodeGoPlan()},
		Models:     res.Models,
		Pricing:    res.Pricing,
		PlanModels: res.Estimates,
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
