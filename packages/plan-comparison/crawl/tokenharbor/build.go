package tokenharbor

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// thEstimatorProps is the estimator props object embedded in the /pricing flight payload.
type thEstimatorProps struct {
	Costs  map[string]float64          `json:"costs"`
	Models map[string]thEstimatorModel `json:"models"`
	Promos map[string]thPromo          `json:"promos"`
}

type thEstimatorModel struct {
	Tier  string `json:"tier"`
	Label string `json:"label"`
}

type thPromo struct {
	Cost     float64 `json:"cost"`
	Multiple float64 `json:"multiple"`
}

// flexStringList accepts a JSON string array or a flight reference string
// (e.g. "$29:props:...") which it treats as empty.
type flexStringList []string

func (f *flexStringList) UnmarshalJSON(data []byte) error {
	data = trimSpaceBytes(data)
	if len(data) == 0 || data[0] != '[' {
		*f = nil
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*f = list
	return nil
}

func trimSpaceBytes(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\n' || b[0] == '\r') {
		b = b[1:]
	}
	return b
}

type thCache struct {
	Read  *float64 `json:"read"`
	Write *float64 `json:"write"`
}

type thPeakWindow struct {
	StartMinuteUTC int   `json:"startMinuteUtc"`
	EndMinuteUTC   int   `json:"endMinuteUtc"`
	Days           []int `json:"days"`
}

type thOffPeakHours struct {
	StartMinuteUTC int            `json:"startMinuteUtc"`
	EndMinuteUTC   int            `json:"endMinuteUtc"`
	PeakWindows    []thPeakWindow `json:"peakWindows"`
}

type thOffPeak struct {
	PriceIn   float64         `json:"priceIn"`
	PriceOut  float64         `json:"priceOut"`
	CacheRead *float64        `json:"cacheRead"`
	Window    string          `json:"window"`
	Hours     *thOffPeakHours `json:"hours"`
}

func peakWindowsFromHours(hours *thOffPeakHours) []models.PricingWindow {
	if hours == nil {
		return nil
	}
	if len(hours.PeakWindows) > 0 {
		out := make([]models.PricingWindow, 0, len(hours.PeakWindows))
		for _, w := range hours.PeakWindows {
			out = append(out, models.PricingWindow{
				Days:           append([]int(nil), w.Days...),
				StartMinuteUTC: w.StartMinuteUTC,
				EndMinuteUTC:   w.EndMinuteUTC,
			})
		}
		return out
	}
	var out []models.PricingWindow
	if hours.StartMinuteUTC > 0 {
		out = append(out, models.PricingWindow{Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinuteUTC: 0, EndMinuteUTC: hours.StartMinuteUTC})
	}
	if hours.EndMinuteUTC > 0 && hours.EndMinuteUTC < 1440 {
		out = append(out, models.PricingWindow{Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinuteUTC: hours.EndMinuteUTC, EndMinuteUTC: 1440})
	}
	return out
}

type thCatalogRow struct {
	Surface         string         `json:"surface"`
	Label           string         `json:"label"`
	PriceIn         float64        `json:"priceIn"`
	PriceOut        float64        `json:"priceOut"`
	ListIn          *float64       `json:"listIn"`
	ListOut         *float64       `json:"listOut"`
	InputModalities flexStringList `json:"inputModalities"`
	Cache           *thCache       `json:"cache"`
	ContextWindow   float64        `json:"contextWindow"`
	MaxOutput       float64        `json:"maxOutput"`
	OffPeak         *thOffPeak     `json:"offPeak"`
}

type thCatalogPayload struct {
	Rows      []thCatalogRow `json:"rows"`
	FreeRows  []thCatalogRow `json:"freeRows"`
	OtherRows []thCatalogRow `json:"otherRows"`
}

// paidFreeTierAliases are free-tier estimator entries whose paid routes are
// covered by the Agent Pass (see design §4.2).
var paidFreeTierAliases = map[string]bool{
	"deepseek-v4.1-flash": true,
	"mimo-v2.6-flash":     true,
}

type boostWindow struct {
	rate           float64
	from           time.Time // inclusive
	untilExclusive time.Time
}

// boostRates mirrors the client script's agent boost-rate constants
// (module 512376) evaluated at crawl time: GLM is always active, the rest are
// windowed with the script's exact instants ([from, until) semantics).
// Promo-priced models are handled via the promos map instead and never take
// a rate on top (no promo model appears in this map).
var boostRates = map[string]boostWindow{
	"glm-5.3-flash":       {rate: 0.5},
	"deepseek-v4.1-flash": {rate: 0.5, from: time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC), untilExclusive: time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC)},
	"qwen3.8-flash":       {rate: 0.5, from: time.Date(2026, 9, 20, 13, 0, 0, 0, time.UTC), untilExclusive: time.Date(2026, 10, 4, 13, 0, 0, 0, time.UTC)},
	"claude-haiku-5.5":    {rate: 0.5, from: time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC), untilExclusive: time.Date(2026, 10, 15, 13, 0, 0, 0, time.UTC)},
}

func activeBoostRate(alias string, now time.Time) float64 {
	w, ok := boostRates[alias]
	if !ok || w.rate <= 0 || w.rate >= 1 {
		return 0
	}
	if w.from.IsZero() {
		return w.rate
	}
	now = now.UTC()
	if now.Before(w.from) || !now.Before(w.untilExclusive) {
		return 0
	}
	return w.rate
}

func floorDiv(allowance, cost float64) float64 {
	if allowance <= 0 || cost <= 0 {
		return 0
	}
	return math.Floor(allowance / cost)
}

func estimatorCost(input, output, cacheRead, cacheWrite float64) float64 {
	uncached := input
	if cacheWrite > 0 {
		uncached = cacheWrite
	}
	return (2000*uncached + 8000*cacheRead + 1000*output) / 1e6
}

func roundMicros(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func effectivePricingScale(rawInput, rawOutput, rawCacheRead, rawCacheWrite, effectiveCost float64) float64 {
	rawCost := estimatorCost(rawInput, rawOutput, rawCacheRead, rawCacheWrite)
	if rawCost <= 0 || effectiveCost <= 0 {
		return 1
	}
	return effectiveCost / rawCost
}

func extractEstimatorProps(pricingHTML []byte) (thEstimatorProps, bool) {
	for _, corpus := range flightCorpora(string(pricingHTML)) {
		var props thEstimatorProps
		if extractJSONObjectAfter(corpus, `"costs"`, &props) && len(props.Costs) > 0 && len(props.Models) > 0 {
			return props, true
		}
	}
	return thEstimatorProps{}, false
}

// extractCatalogPayload finds the first enclosing object of a `"rows"` anchor
// that actually carries catalog rows (skipping decoy objects such as
// `{"rows":null}` elsewhere in the flight payload).
func extractCatalogPayload(corpus string) (thCatalogPayload, bool) {
	from := 0
	for {
		idx := strings.Index(corpus[from:], `"rows"`)
		if idx < 0 {
			return thCatalogPayload{}, false
		}
		pos := from + idx
		if raw, ok := findEnclosingJSONObject(corpus, pos, 64); ok {
			var payload thCatalogPayload
			if err := json.Unmarshal([]byte(raw), &payload); err == nil &&
				len(payload.Rows)+len(payload.FreeRows)+len(payload.OtherRows) > 0 {
				return payload, true
			}
		}
		from = pos + len(`"rows"`)
	}
}

func extractCatalog(modelsHTML []byte) map[string]thCatalogRow {
	bySurface := map[string]thCatalogRow{}
	for _, corpus := range flightCorpora(string(modelsHTML)) {
		payload, ok := extractCatalogPayload(corpus)
		if !ok {
			continue
		}
		for _, group := range [][]thCatalogRow{payload.Rows, payload.OtherRows, payload.FreeRows} {
			for _, row := range group {
				surface := strings.TrimSpace(row.Surface)
				if surface == "" || strings.HasSuffix(surface, ":free") {
					continue
				}
				if _, exists := bySurface[surface]; exists {
					continue
				}
				bySurface[surface] = row
			}
		}
		if len(bySurface) > 0 {
			break
		}
	}
	return bySurface
}

// buildProviderData parses Token Harbor's /pricing estimator props and /models
// catalog into Agent Pass models, pricing rows, and script-exact estimates.
func buildProviderData(pricingHTML []byte, modelsHTML []byte, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	props, ok := extractEstimatorProps(pricingHTML)
	if !ok {
		return models.ProviderSyncData{}, crawl.ErrEmptyCrawlResult
	}
	catalog := extractCatalog(modelsHTML)

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = crawl.TokenHarborPricingURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()

	provider := models.DefaultTokenHarborProvider()
	plan := models.DefaultTokenHarborAgentPlan()

	aliases := make([]string, 0, len(props.Models))
	for alias := range props.Models {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)

	var outModels []models.AIModel
	var pricing []models.ModelPricing
	var estimates []models.PlanModelEstimate

	for _, alias := range aliases {
		entry := props.Models[alias]
		baseCost, hasCost := props.Costs[alias]
		if !hasCost || baseCost <= 0 {
			continue
		}
		if entry.Tier != "agent" && !paidFreeTierAliases[alias] {
			continue
		}

		promo, hasPromo := props.Promos[alias]
		promoActive := hasPromo && promo.Cost > 0
		modelID := alias
		row, hasRow := catalog[alias]

		name := strings.TrimSpace(entry.Label)
		if hasRow && strings.TrimSpace(row.Label) != "" {
			name = strings.TrimSpace(row.Label)
		}
		if name == "" {
			name = modelID
		}

		// The catalog exposes no reasoning flag, so SupportsReasoning stays
		// false (unknown) rather than fabricated; store merge ORs it with
		// other providers. Vision derives from the image input modality.
		aiModel := models.AIModel{
			ID:             modelID,
			Slug:           models.SlugFromCanonicalID(modelID),
			Name:           name,
			SupportsText:   true,
			SupportsVision: hasRow && slices.Contains(row.InputModalities, "image"),
		}
		if hasRow {
			if row.ContextWindow > 0 {
				ctxWin := int64(row.ContextWindow)
				aiModel.ContextWindow = &ctxWin
			}
			if row.MaxOutput > 0 {
				outLim := int64(row.MaxOutput)
				aiModel.OutputLimit = &outLim
			}
		}
		outModels = append(outModels, aiModel)

		// Pricing rows from the catalog surface; skip all-zero rows (Muse Ember).
		var cacheRead, cacheWriteVal float64
		hasCacheWrite := false
		if hasRow && row.Cache != nil {
			if row.Cache.Read != nil {
				cacheRead = *row.Cache.Read
			}
			if row.Cache.Write != nil && *row.Cache.Write > 0 {
				cacheWriteVal = *row.Cache.Write
				hasCacheWrite = true
			}
		}
		if hasRow && (row.PriceIn != 0 || row.PriceOut != 0 || cacheRead != 0 || hasCacheWrite) {
			var windows []models.PricingWindow
			if row.OffPeak != nil {
				windows = peakWindowsFromHours(row.OffPeak.Hours)
			}
			// When the catalog lists a higher standard rate (listIn/listOut)
			// above the pay-as-you-go price, Agent Pass usage charges the
			// estimator's effective cost scale (e.g. DeepSeek V4.1 Flash 1017
			// charges Pass usage $0.30/$1.20/$0.006 vs $0.15/$0.60/$0.003 API).
			effectiveCost := baseCost
			if promoActive {
				effectiveCost = promo.Cost
			}
			scale := 1.0
			if (row.ListIn != nil && *row.ListIn > row.PriceIn) || (row.ListOut != nil && *row.ListOut > row.PriceOut) {
				scale = effectivePricingScale(row.PriceIn, row.PriceOut, cacheRead, cacheWriteVal, effectiveCost)
			}
			stdRow := models.ModelPricing{
				ProviderID: provider.ID,
				ModelID:    modelID,
				Tier:       models.TierStandard,
				Input:      roundMicros(row.PriceIn * scale),
				Output:     roundMicros(row.PriceOut * scale),
				CacheRead:  roundMicros(cacheRead * scale),
			}
			if hasCacheWrite {
				cw := roundMicros(cacheWriteVal * scale)
				stdRow.CacheWrite = &cw
			}
			if len(windows) > 0 {
				stdRow.PeakWindows = models.NewPeakWindows(windows)
				schedule := crawl.FormatWindowsUTC(windows)
				stdRow.PeakSchedule = &schedule
			}
			pricing = append(pricing, stdRow)

			if row.OffPeak != nil && (row.OffPeak.PriceIn != 0 || row.OffPeak.PriceOut != 0) &&
				(row.OffPeak.PriceIn != row.PriceIn || row.OffPeak.PriceOut != row.PriceOut) {
				offCache := cacheRead
				if row.OffPeak.CacheRead != nil {
					offCache = *row.OffPeak.CacheRead
				}
				offRow := models.ModelPricing{
					ProviderID: provider.ID,
					ModelID:    modelID,
					Tier:       models.TierOffPeak,
					Input:      roundMicros(row.OffPeak.PriceIn * scale),
					Output:     roundMicros(row.OffPeak.PriceOut * scale),
					CacheRead:  roundMicros(offCache * scale),
				}
				if hasCacheWrite {
					cw := roundMicros(cacheWriteVal * scale)
					offRow.CacheWrite = &cw
				}
				if w := strings.TrimSpace(row.OffPeak.Window); w != "" {
					offRow.PeakSchedule = &w
				}
				pricing = append(pricing, offRow)
			}
		}

		// Estimates replicate the site estimator: a promo cost replaces the
		// base cost for request counts just as pricing rows already reflect the
		// effective promo cost. Because the discount is already in pricing,
		// promos set neither boost multiple nor base estimate (otherwise the
		// frontend infers a second allowance boost); only an active rate boost
		// sets boost multiple and splits base/boosted counts.
		rate := 0.0
		if !promoActive {
			rate = activeBoostRate(alias, ts)
		}

		monthBase := floorDiv(plan.MonthlyCreditUSD, baseCost)
		month := monthBase
		var boostMultiple, baseEst *float64
		if promoActive {
			month = floorDiv(plan.MonthlyCreditUSD, promo.Cost)
		} else if rate > 0 {
			month = math.Floor(monthBase / rate)
			m := 1 / rate
			boostMultiple = &m
			baseEst = &monthBase
		}

		weekBase := floorDiv(2.5, baseCost)
		week := weekBase
		if promoActive {
			week = floorDiv(2.5, promo.Cost)
		} else if rate > 0 {
			week = math.Floor(weekBase / rate)
		}

		src := sourceURL
		tsCopy := ts
		estimates = append(estimates, models.PlanModelEstimate{
			PlanID:            plan.ID,
			ModelID:           modelID,
			MonthlyCreditsUSD: plan.MonthlyCreditUSD,
			EstPerWeek:        &week,
			EstPerMonth:       &month,
			BoostMultiple:     boostMultiple,
			BaseEstPerMonth:   baseEst,
			SourceURL:         &src,
			FetchedAt:         &tsCopy,
		})
	}

	if len(outModels) == 0 {
		return models.ProviderSyncData{}, fmt.Errorf("tokenharbor: %w", crawl.ErrEmptyCrawlResult)
	}

	return models.ProviderSyncData{
		Provider:   provider,
		Plans:      []models.Plan{plan},
		Models:     outModels,
		Pricing:    pricing,
		PlanModels: estimates,
	}, nil
}
