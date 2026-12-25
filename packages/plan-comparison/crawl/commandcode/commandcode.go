package commandcode

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

const (
	ccDefaultInputTokens        = 800.0
	ccDefaultCacheReadTokens    = 50000.0
	ccFallbackCreditUSD         = 6.0
	ccGoatFallbackCreditUSD     = 20.0
	ccDefault5hFraction         = 0.3
	ccDefaultWeeklyFraction     = 0.6
	ccGoatDefault5hFraction     = 0.2
	ccGoatDefaultWeeklyFraction = 0.5
	ccMaxPeakScheduleRunes      = 128
	ccMaxFlightRefDepth         = 4
)

// CommandCodeResult holds the parsed paid Go catalog, pricing rows, and Go plan
// estimates extracted from Command Code's Next.js Flight payload.
type CommandCodeResult struct {
	Models    []models.AIModel
	Pricing   []models.ModelPricing
	Estimates []models.PlanModelEstimate
}

// OutputTokensForVendor returns Command Code's vendor-specific output token
// assumption per request used for Go plan estimate math.
func OutputTokensForVendor(vendor string) float64 {
	key := strings.NewReplacer(" ", "", ".", "").Replace(strings.ToLower(strings.TrimSpace(vendor)))
	switch key {
	case "minimax":
		return 125
	case "zai":
		return 150
	case "openai":
		return 160
	case "anthropic":
		return 180
	default:
		return 200
	}
}

// ccOpt decodes optional Next.js Flight values where `"$undefined"` represents nil.
type ccOpt[T any] struct {
	Val *T
}

func (o *ccOpt[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		o.Val = nil
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err == nil && s == "$undefined" {
			o.Val = nil
			return nil
		}
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Val = &v
	return nil
}

type ccRates struct {
	Input      ccOpt[float64] `json:"input"`
	Output     ccOpt[float64] `json:"output"`
	CacheRead  ccOpt[float64] `json:"cacheRead"`
	CacheWrite ccOpt[float64] `json:"cacheWrite"`
}

type ccCostTuple struct {
	InputCost     ccOpt[float64] `json:"inputCost"`
	OutputCost    ccOpt[float64] `json:"outputCost"`
	CacheReadCost ccOpt[float64] `json:"cacheReadCost"`
}

type ccDeal struct {
	Free    ccOpt[bool]   `json:"free"`
	Expires ccOpt[string] `json:"expires"`
}

type ccCaps struct {
	Text      ccOpt[bool] `json:"text"`
	Vision    ccOpt[bool] `json:"vision"`
	Reasoning ccOpt[bool] `json:"reasoning"`
}

type ccCatalogTimeOfDay struct {
	Effective ccOpt[string]  `json:"effective"`
	Peak      ccOpt[ccRates] `json:"peak"`
	OffPeak   ccOpt[ccRates] `json:"offPeak"`
	Windows   ccOpt[string]  `json:"windows"`
}

type ccModelItem struct {
	ID                string                     `json:"id"`
	Slug              string                     `json:"slug"`
	Name              string                     `json:"name"`
	Vendor            string                     `json:"vendor"`
	MinPlanName       string                     `json:"minPlanName"`
	Decision          ccOpt[bool]                `json:"decision"`
	ContextWindow     ccOpt[float64]             `json:"contextWindow"`
	Vision            ccOpt[bool]                `json:"vision"`
	Reasoning         ccOpt[bool]                `json:"reasoning"`
	Caps              ccOpt[ccCaps]              `json:"caps"`
	ReleaseDate       ccOpt[string]              `json:"releaseDate"`
	IntelligenceIndex ccOpt[float64]             `json:"intelligenceIndex"`
	CodingIndex       ccOpt[float64]             `json:"codingIndex"`
	Deal              ccOpt[ccDeal]              `json:"deal"`
	Tiers             []struct{ Rates *ccRates } `json:"tiers"`
	TimeOfDay         ccOpt[ccCatalogTimeOfDay]  `json:"timeOfDay"`
}

type ccGoatTimeOfDay struct {
	Effective ccOpt[string]      `json:"effective"`
	Peak      ccOpt[ccCostTuple] `json:"peak"`
	OffPeak   ccOpt[ccCostTuple] `json:"offPeak"`
}

type ccShape struct {
	InputTokens     ccOpt[float64] `json:"inputTokens"`
	OutputTokens    ccOpt[float64] `json:"outputTokens"`
	CacheReadTokens ccOpt[float64] `json:"cacheReadTokens"`
}

type ccBudgetStep struct {
	At        string         `json:"at"`
	BudgetUSD ccOpt[float64] `json:"budgetUsd"`
}

type ccGoatRow struct {
	Name        string                 `json:"name"`
	BudgetUSD   ccOpt[float64]         `json:"budgetUsd"`
	BudgetSteps ccOpt[[]ccBudgetStep]  `json:"budgetSteps"`
	Rates       ccOpt[ccCostTuple]     `json:"rates"`
	Shape       ccOpt[ccShape]         `json:"shape"`
	TimeOfDay   ccOpt[ccGoatTimeOfDay] `json:"timeOfDay"`
}

type ccGoatTable struct {
	Rows             []json.RawMessage `json:"rows"`
	FiveHourFraction ccOpt[float64]    `json:"fiveHourFraction"`
	WeeklyFraction   ccOpt[float64]    `json:"weeklyFraction"`
}

type ccOlderModelRow struct {
	Name    string         `json:"name"`
	Rates   ccOpt[ccRates] `json:"rates"`
	Credits string         `json:"credits"`
}

type ccParsedModel struct {
	model    models.AIModel
	vendor   string
	stdRates costTriple
}

type costTriple struct {
	input      float64
	output     float64
	cacheRead  float64
	cacheWrite *float64
}

// ParseCommandCodeGo parses Command Code's `/docs/plans/go` HTML page and
// produces paid Go models, pricing rows, and monthly/weekly/5h estimates.
func ParseCommandCodeGo(htmlStr string, now time.Time, sourceURL string) (CommandCodeResult, error) {
	corpora := extractCommandCodeCorpora(htmlStr)
	catalogItems := extractCommandCodeCatalog(corpora)
	if len(catalogItems) == 0 {
		return CommandCodeResult{}, crawl.ErrEmptyCrawlResult
	}

	providerID := models.DefaultCommandCodeProvider().ID
	planID := models.DefaultCommandCodeGoPlan().ID

	parsedModels, pricing := filterAndBuildCommandCodeModels(catalogItems, providerID, now, false)
	if len(parsedModels) == 0 {
		return CommandCodeResult{}, crawl.ErrEmptyCrawlResult
	}

	outModels := make([]models.AIModel, 0, len(parsedModels))
	for _, pm := range parsedModels {
		outModels = append(outModels, pm.model)
	}

	srcURL := trimmedOrDefault(sourceURL, crawl.CommandCodeGoURL)
	fetchedAt := now.UTC()
	estimates, _ := buildEstimatesForPlan(corpora, parsedModels, planID, ccFallbackCreditUSD, ccDefault5hFraction, ccDefaultWeeklyFraction, srcURL, fetchedAt)

	if len(outModels) == 0 || len(estimates) == 0 {
		return CommandCodeResult{}, crawl.ErrEmptyCrawlResult
	}

	return CommandCodeResult{
		Models:    outModels,
		Pricing:   pricing,
		Estimates: estimates,
	}, nil
}

// buildEstimatesForPlan runs the estimates-table -> older-models -> fallback
// pipeline for one plan against one docs page's corpora. It also returns how
// many table rows produced an estimate, so callers can tell a collapsed table
// (zero matches) apart from a healthy one. Table rows with explicitly zero
// output/cache rates are marked covered without an estimate; rows with no
// rates tuple at all stay uncovered and fall through.
func buildEstimatesForPlan(corpora []string, subset []ccParsedModel, planID string, fallbackCredit, fiveHourDefault, weeklyDefault float64, srcURL string, fetchedAt time.Time) ([]models.PlanModelEstimate, int) {
	byMatchName := make(map[string]ccParsedModel, len(subset))
	for _, pm := range subset {
		key := models.MatchName(pm.model.Name)
		if key != "" {
			if _, exists := byMatchName[key]; !exists {
				byMatchName[key] = pm
			}
		}
	}

	estimates := make([]models.PlanModelEstimate, 0, len(subset))
	covered := make(map[string]bool, len(subset))

	fiveHourFrac := fiveHourDefault
	weeklyFrac := weeklyDefault
	tableMatched := 0

	if goatTable, ok := extractGoatEstimatesTable(corpora); ok {
		if goatTable.FiveHourFraction.Val != nil && *goatTable.FiveHourFraction.Val > 0 {
			fiveHourFrac = *goatTable.FiveHourFraction.Val
		}
		if goatTable.WeeklyFraction.Val != nil && *goatTable.WeeklyFraction.Val > 0 {
			weeklyFrac = *goatTable.WeeklyFraction.Val
		}

		goatRows := decodeGoatRowsWithRefs(goatTable.Rows)
		for _, row := range goatRows {
			pm, exists := byMatchName[models.MatchName(row.Name)]
			if !exists || covered[pm.model.ID] {
				continue
			}

			budget := resolveGoatBudget(row, fetchedAt, fallbackCredit)

			rates := effectiveGoatCost(row, fetchedAt)
			hasTuple := row.Rates.Val != nil || (row.TimeOfDay.Val != nil && row.TimeOfDay.Val.OffPeak.Val != nil && isTimeOfDayEffective(row.TimeOfDay.Val.Effective.Val, fetchedAt))
			if !hasTuple {
				continue
			}
			covered[pm.model.ID] = true
			if rates.output <= 0 && rates.cacheRead <= 0 {
				continue
			}
			tableMatched++
			inTok, outTok, cacheTok := resolveGoatShape(row.Shape.Val, pm.vendor)
			estimates = append(estimates, buildCCEstimate(
				planID, pm.model.ID, budget,
				inTok, outTok, cacheTok,
				rates, fiveHourFrac, weeklyFrac,
				srcURL, fetchedAt,
			))
		}
	}

	if olderRows := extractOlderModelRows(corpora); len(olderRows) > 0 {
		for _, row := range olderRows {
			pm, exists := byMatchName[models.MatchName(row.Name)]
			if !exists || covered[pm.model.ID] {
				continue
			}
			credits := parseCreditsUSD(row.Credits, fallbackCredit)
			rates := pm.stdRates
			if row.Rates.Val != nil {
				rates = tripleFromCCRates(row.Rates.Val)
			}
			covered[pm.model.ID] = true
			estimates = append(estimates, buildCCEstimate(
				planID, pm.model.ID, credits,
				ccDefaultInputTokens, OutputTokensForVendor(pm.vendor), ccDefaultCacheReadTokens,
				rates, fiveHourFrac, weeklyFrac,
				srcURL, fetchedAt,
			))
		}
	}

	for _, pm := range subset {
		if covered[pm.model.ID] {
			continue
		}
		covered[pm.model.ID] = true
		estimates = append(estimates, buildCCEstimate(
			planID, pm.model.ID, fallbackCredit,
			ccDefaultInputTokens, OutputTokensForVendor(pm.vendor), ccDefaultCacheReadTokens,
			pm.stdRates, fiveHourFrac, weeklyFrac,
			srcURL, fetchedAt,
		))
	}

	return estimates, tableMatched
}

// parseGoatPlan parses the GOAT docs page against the union (Go + GOAT)
// catalog from the Go page. It reports ok=false when the GOAT estimates
// table is unavailable so callers can degrade to a Go-only payload.
func parseGoatPlan(goHTML, goatHTML string, now time.Time) ([]models.AIModel, []models.ModelPricing, []models.PlanModelEstimate, bool) {
	goCorpora := extractCommandCodeCorpora(goHTML)
	catalogItems := extractCommandCodeCatalog(goCorpora)
	if len(catalogItems) == 0 {
		return nil, nil, nil, false
	}

	providerID := models.DefaultCommandCodeProvider().ID
	// Both docs pages embed the same full catalog (verified 2026-12-13), so
	// union models/pricing are parsed from the Go page above.
	parsedModels, pricing := filterAndBuildCommandCodeModels(catalogItems, providerID, now, true)
	if len(parsedModels) == 0 {
		return nil, nil, nil, false
	}

	goatCorpora := extractCommandCodeCorpora(goatHTML)
	if _, ok := extractGoatEstimatesTable(goatCorpora); !ok {
		return nil, nil, nil, false
	}

	estimates, tableMatched := buildEstimatesForPlan(goatCorpora, parsedModels, models.DefaultCommandCodeGoatPlan().ID, ccGoatFallbackCreditUSD, ccGoatDefault5hFraction, ccGoatDefaultWeeklyFraction, crawl.CommandCodeGoatURL, now.UTC())
	if tableMatched == 0 || len(estimates) == 0 {
		return nil, nil, nil, false
	}

	outModels := make([]models.AIModel, 0, len(parsedModels))
	for _, pm := range parsedModels {
		outModels = append(outModels, pm.model)
	}
	return outModels, pricing, estimates, true
}

func filterAndBuildCommandCodeModels(items []ccModelItem, providerID string, now time.Time, includeGoat bool) ([]ccParsedModel, []models.ModelPricing) {
	parsedModels := make([]ccParsedModel, 0, len(items))
	pricing := make([]models.ModelPricing, 0, len(items))
	seen := make(map[string]bool, len(items))

	for _, item := range items {
		if item.Decision.Val != nil && *item.Decision.Val {
			continue
		}
		minPlan := strings.ToLower(strings.TrimSpace(item.MinPlanName))
		if minPlan != "" && minPlan != "go" && !(includeGoat && minPlan == "goat") {
			continue
		}

		modelID := models.BareLowerID(item.ID)
		// Command Code keeps the legacy ID for its "(latest)" V4.1 Flash item;
		// since 2026-12-15 it serves 1214 weights under that ID (rates unchanged).
		if modelID == "deepseek-v4.1-flash" {
			modelID = "deepseek-v4.1-flash-1214"
		}
		if modelID == "" || seen[modelID] {
			continue
		}

		if strings.EqualFold(strings.TrimSpace(item.Vendor), "Stealth") {
			continue
		}
		releaseDate := models.NormalizeReleaseDate(item.ReleaseDate.Val)
		if item.ContextWindow.Val == nil && item.IntelligenceIndex.Val == nil && item.CodingIndex.Val == nil && releaseDate == nil {
			continue
		}

		if isActiveFreeDeal(item.Deal.Val, now) {
			continue
		}

		var tier0 *ccRates
		if len(item.Tiers) > 0 && item.Tiers[0].Rates != nil {
			tier0 = item.Tiers[0].Rates
			t0 := tripleFromCCRates(tier0)
			if t0.input == 0 && t0.output == 0 && t0.cacheRead == 0 {
				continue
			}
		}

		seen[modelID] = true
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = modelID
		}

		supportsText := true
		var supportsVision, supportsReasoning bool
		if item.Caps.Val != nil {
			if item.Caps.Val.Text.Val != nil {
				supportsText = *item.Caps.Val.Text.Val
			}
			if item.Caps.Val.Vision.Val != nil {
				supportsVision = *item.Caps.Val.Vision.Val
			}
			if item.Caps.Val.Reasoning.Val != nil {
				supportsReasoning = *item.Caps.Val.Reasoning.Val
			}
		}
		if item.Vision.Val != nil && *item.Vision.Val {
			supportsVision = true
		}
		if item.Reasoning.Val != nil && *item.Reasoning.Val {
			supportsReasoning = true
		}

		stdTriple := tripleFromCCRates(tier0)
		var peakTriple *costTriple
		var peakSchedule *string
		var peakWindows []models.PricingWindow
		if tod := item.TimeOfDay.Val; tod != nil {
			if tod.OffPeak.Val != nil && isTimeOfDayEffective(tod.Effective.Val, now) {
				stdTriple = tripleFromCCRates(tod.OffPeak.Val)
			}
			if tod.Peak.Val != nil {
				pt := tripleFromCCRates(tod.Peak.Val)
				peakTriple = &pt
				peakSchedule = truncateRunesPtr(tod.Windows.Val, ccMaxPeakScheduleRunes)
				if tod.Windows.Val != nil {
					peakWindows = crawl.ParseScheduleWindows(*tod.Windows.Val)
				}
			}
		}

		m := models.AIModel{
			ID:                modelID,
			Slug:              models.SlugFromCanonicalID(modelID),
			Name:              name,
			ContextWindow:     models.Int64PtrFromFloatPtr(item.ContextWindow.Val),
			SupportsText:      supportsText,
			SupportsVision:    supportsVision,
			SupportsReasoning: supportsReasoning,
		}
		parsedModels = append(parsedModels, ccParsedModel{
			model:    m,
			vendor:   item.Vendor,
			stdRates: stdTriple,
		})

		pricing = append(pricing, models.ModelPricing{
			ProviderID: providerID,
			ModelID:    modelID,
			Tier:       models.TierStandard,
			Input:      stdTriple.input,
			Output:     stdTriple.output,
			CacheRead:  stdTriple.cacheRead,
			CacheWrite: stdTriple.cacheWrite,
		})
		if peakTriple != nil {
			pricing = append(pricing, models.ModelPricing{
				ProviderID:   providerID,
				ModelID:      modelID,
				Tier:         models.TierPeak,
				PeakSchedule: peakSchedule,
				PeakWindows:  models.NewPeakWindows(peakWindows),
				Input:        peakTriple.input,
				Output:       peakTriple.output,
				CacheRead:    peakTriple.cacheRead,
				CacheWrite:   peakTriple.cacheWrite,
			})
		}
	}

	return parsedModels, pricing
}

func isActiveFreeDeal(deal *ccDeal, now time.Time) bool {
	if deal == nil || deal.Free.Val == nil || !*deal.Free.Val {
		return false
	}
	if deal.Expires.Val == nil || strings.TrimSpace(*deal.Expires.Val) == "" {
		return true
	}
	exp, err := parseFlexibleTime(*deal.Expires.Val)
	if err != nil {
		return true
	}
	return !exp.Before(now)
}

func isTimeOfDayEffective(effective *string, now time.Time) bool {
	if effective == nil || strings.TrimSpace(*effective) == "" {
		return true
	}
	effTime, err := parseFlexibleTime(*effective)
	if err != nil {
		return true
	}
	return !effTime.After(now)
}

func parseFlexibleTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, strconv.ErrSyntax
}

func tripleFromCCRates(r *ccRates) costTriple {
	if r == nil {
		return costTriple{}
	}
	var res costTriple
	if r.Input.Val != nil {
		res.input = *r.Input.Val
	}
	if r.Output.Val != nil {
		res.output = *r.Output.Val
	}
	if r.CacheRead.Val != nil {
		res.cacheRead = *r.CacheRead.Val
	}
	if r.CacheWrite.Val != nil {
		cw := *r.CacheWrite.Val
		res.cacheWrite = &cw
	}
	return res
}

func truncateRunesPtr(s *string, maxRunes int) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	runes := []rune(trimmed)
	if len(runes) > maxRunes {
		trimmed = string(runes[:maxRunes])
	}
	return &trimmed
}

func resolveGoatBudget(row ccGoatRow, now time.Time, fallback float64) float64 {
	budget := fallback
	if row.BudgetUSD.Val != nil && *row.BudgetUSD.Val > 0 {
		budget = *row.BudgetUSD.Val
	}
	if row.BudgetSteps.Val != nil {
		steps := *row.BudgetSteps.Val
		var selected *ccBudgetStep
		for i := range steps {
			at, err := parseFlexibleTime(steps[i].At)
			if err == nil && !at.After(now) {
				selected = &steps[i]
			}
		}
		if selected != nil && selected.BudgetUSD.Val != nil && *selected.BudgetUSD.Val > 0 {
			budget = *selected.BudgetUSD.Val
		}
	}
	return budget
}

func effectiveGoatCost(row ccGoatRow, now time.Time) costTriple {
	var tuple *ccCostTuple
	if row.TimeOfDay.Val != nil && row.TimeOfDay.Val.OffPeak.Val != nil && isTimeOfDayEffective(row.TimeOfDay.Val.Effective.Val, now) {
		tuple = row.TimeOfDay.Val.OffPeak.Val
	} else if row.Rates.Val != nil {
		tuple = row.Rates.Val
	}
	if tuple == nil {
		return costTriple{}
	}
	var res costTriple
	if tuple.InputCost.Val != nil {
		res.input = *tuple.InputCost.Val
	}
	if tuple.OutputCost.Val != nil {
		res.output = *tuple.OutputCost.Val
	}
	if tuple.CacheReadCost.Val != nil {
		res.cacheRead = *tuple.CacheReadCost.Val
	}
	return res
}

func resolveGoatShape(shape *ccShape, vendor string) (inTok, outTok, cacheTok float64) {
	inTok = ccDefaultInputTokens
	outTok = OutputTokensForVendor(vendor)
	cacheTok = ccDefaultCacheReadTokens

	if shape == nil {
		return
	}
	if shape.InputTokens.Val != nil && *shape.InputTokens.Val > 0 {
		inTok = *shape.InputTokens.Val
	}
	if shape.OutputTokens.Val != nil && *shape.OutputTokens.Val > 0 {
		outTok = *shape.OutputTokens.Val
	}
	if shape.CacheReadTokens.Val != nil && *shape.CacheReadTokens.Val >= 0 {
		cacheTok = *shape.CacheReadTokens.Val
	}
	return
}

func parseCreditsUSD(raw string, fallback float64) float64 {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "$", ""))
	if val, err := strconv.ParseFloat(cleaned, 64); err == nil && val > 0 {
		return val
	}
	return fallback
}

func trimmedOrDefault(s, fallback string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return fallback
}
