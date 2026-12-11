package crawl

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"plancomparison/models"
)

const (
	ccDefaultInputTokens     = 800.0
	ccDefaultCacheReadTokens = 50000.0
	ccFallbackCreditUSD      = 6.0
	ccDefault5hFraction      = 0.3
	ccDefaultWeeklyFraction  = 0.6
	ccMaxPeakScheduleRunes   = 128
	ccMaxFlightRefDepth      = 4
)

var (
	flightRowRefRe = regexp.MustCompile(`^\$[^:]*:props:rows:(\d+)(?::(.+))?$`)
	flightPushRe   = regexp.MustCompile(`self\.__next_f\.push\(\[\s*\d+\s*,\s*"`)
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
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "minimax":
		return 125
	case "z.ai", "zai":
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

type ccGoatRow struct {
	Name      string                 `json:"name"`
	BudgetUSD ccOpt[float64]         `json:"budgetUsd"`
	Rates     ccOpt[ccCostTuple]     `json:"rates"`
	Shape     ccOpt[ccShape]         `json:"shape"`
	TimeOfDay ccOpt[ccGoatTimeOfDay] `json:"timeOfDay"`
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
		return CommandCodeResult{}, ErrEmptyCrawlResult
	}

	providerID := models.DefaultCommandCodeProvider().ID
	planID := models.DefaultCommandCodeGoPlan().ID

	parsedModels, pricing := filterAndBuildCommandCodeModels(catalogItems, providerID, now)
	if len(parsedModels) == 0 {
		return CommandCodeResult{}, ErrEmptyCrawlResult
	}

	byMatchName := make(map[string]ccParsedModel, len(parsedModels))
	outModels := make([]models.AIModel, 0, len(parsedModels))
	for _, pm := range parsedModels {
		outModels = append(outModels, pm.model)
		key := models.MatchName(pm.model.Name)
		if key != "" {
			if _, exists := byMatchName[key]; !exists {
				byMatchName[key] = pm
			}
		}
	}

	srcURL := trimmedOrDefault(sourceURL, CommandCodeGoURL)
	fetchedAt := now.UTC()
	estimates := make([]models.PlanModelEstimate, 0, len(parsedModels))
	covered := make(map[string]bool, len(parsedModels))

	fiveHourFrac := ccDefault5hFraction
	weeklyFrac := ccDefaultWeeklyFraction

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

			budget := ccFallbackCreditUSD
			if row.BudgetUSD.Val != nil && *row.BudgetUSD.Val > 0 {
				budget = *row.BudgetUSD.Val
			}

			rates := effectiveGoatCost(row, now)
			inTok, outTok, cacheTok := resolveGoatShape(row.Shape.Val, pm.vendor)
			covered[pm.model.ID] = true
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
			credits := parseCreditsUSD(row.Credits)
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

	for _, pm := range parsedModels {
		if covered[pm.model.ID] {
			continue
		}
		covered[pm.model.ID] = true
		estimates = append(estimates, buildCCEstimate(
			planID, pm.model.ID, ccFallbackCreditUSD,
			ccDefaultInputTokens, OutputTokensForVendor(pm.vendor), ccDefaultCacheReadTokens,
			pm.stdRates, fiveHourFrac, weeklyFrac,
			srcURL, fetchedAt,
		))
	}

	if len(outModels) == 0 || len(estimates) == 0 {
		return CommandCodeResult{}, ErrEmptyCrawlResult
	}

	return CommandCodeResult{
		Models:    outModels,
		Pricing:   pricing,
		Estimates: estimates,
	}, nil
}

func extractCommandCodeCorpora(htmlStr string) []string {
	var corpora []string
	var flightBuf strings.Builder

	locs := flightPushRe.FindAllStringIndex(htmlStr, -1)
	for _, loc := range locs {
		quoteStart := loc[1] - 1
		if quoteStart < 0 || quoteStart >= len(htmlStr) {
			continue
		}
		var chunk string
		dec := json.NewDecoder(strings.NewReader(htmlStr[quoteStart:]))
		if err := dec.Decode(&chunk); err == nil && chunk != "" {
			flightBuf.WriteString(chunk)
		}
	}
	if flightBuf.Len() > 0 {
		corpora = append(corpora, flightBuf.String())
	}
	if htmlStr != "" {
		corpora = append(corpora, htmlStr)
		if strings.Contains(htmlStr, `\"`) {
			unescaped := strings.ReplaceAll(htmlStr, `\"`, `"`)
			unescaped = strings.ReplaceAll(unescaped, `\\`, `\`)
			corpora = append(corpora, unescaped)
		}
	}
	return corpora
}

func extractCommandCodeCatalog(corpora []string) []ccModelItem {
	const key = `"models"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			pos := from + idx + len(key)
			pos = skipJSONSepAndColon(corpus, pos)
			if pos >= 0 && pos < len(corpus) && corpus[pos] == '[' {
				if rawArr, ok := balancedDelimiterSlice(corpus, pos, '[', ']'); ok {
					var items []ccModelItem
					if err := json.Unmarshal([]byte(rawArr), &items); err == nil && len(items) > 0 && hasCatalogShape(items) {
						return items
					}
				}
			}
			from += idx + len(key)
		}
	}
	return nil
}

func hasCatalogShape(items []ccModelItem) bool {
	for _, it := range items {
		if it.ID != "" && it.Name != "" && (len(it.Tiers) > 0 || it.MinPlanName != "" || it.Vendor != "") {
			return true
		}
	}
	return false
}

func skipJSONSepAndColon(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	if pos >= len(s) || s[pos] != ':' {
		return -1
	}
	pos++
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	return pos
}

func filterAndBuildCommandCodeModels(items []ccModelItem, providerID string, now time.Time) ([]ccParsedModel, []models.ModelPricing) {
	parsedModels := make([]ccParsedModel, 0, len(items))
	pricing := make([]models.ModelPricing, 0, len(items))
	seen := make(map[string]bool, len(items))

	for _, item := range items {
		minPlan := strings.ToLower(strings.TrimSpace(item.MinPlanName))
		if minPlan != "" && minPlan != "go" {
			continue
		}

		modelID := models.BareLowerID(item.ID)
		if modelID == "" || seen[modelID] {
			continue
		}

		if strings.EqualFold(strings.TrimSpace(item.Vendor), "Stealth") {
			continue
		}
		releaseDate := normalizeReleaseDate(item.ReleaseDate.Val)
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
		if tod := item.TimeOfDay.Val; tod != nil {
			if tod.OffPeak.Val != nil && isTimeOfDayEffective(tod.Effective.Val, now) {
				stdTriple = tripleFromCCRates(tod.OffPeak.Val)
			}
			if tod.Peak.Val != nil {
				pt := tripleFromCCRates(tod.Peak.Val)
				peakTriple = &pt
				peakSchedule = truncateRunesPtr(tod.Windows.Val, ccMaxPeakScheduleRunes)
			}
		}

		m := models.AIModel{
			ID:                modelID,
			Name:              name,
			ContextWindow:     int64PtrFromFloatPtr(item.ContextWindow.Val),
			SupportsText:      supportsText,
			SupportsVision:    supportsVision,
			SupportsReasoning: supportsReasoning,
			ReleaseDate:       releaseDate,
		}
		parsedModels = append(parsedModels, ccParsedModel{
			model:    m,
			vendor:   item.Vendor,
			stdRates: stdTriple,
		})

		pricing = append(pricing, models.ModelPricing{
			ProviderID: providerID,
			ModelID:    modelID,
			Tier:       "standard",
			Input:      stdTriple.input,
			Output:     stdTriple.output,
			CacheRead:  stdTriple.cacheRead,
			CacheWrite: stdTriple.cacheWrite,
		})
		if peakTriple != nil {
			pricing = append(pricing, models.ModelPricing{
				ProviderID:   providerID,
				ModelID:      modelID,
				Tier:         "peak",
				PeakSchedule: peakSchedule,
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

func extractGoatEstimatesTable(corpora []string) (ccGoatTable, bool) {
	const key = `"fiveHourFraction"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			absIdx := from + idx
			if objRaw, ok := findEnclosingJSONObject(corpus, absIdx, 1<<20); ok {
				var table ccGoatTable
				if err := json.Unmarshal([]byte(objRaw), &table); err == nil && len(table.Rows) > 0 {
					return table, true
				}
			}
			from = absIdx + len(key)
		}
	}
	return ccGoatTable{}, false
}

func findEnclosingJSONObject(s string, insideIdx, maxBack int) (string, bool) {
	minPos := insideIdx - maxBack
	if minPos < 0 {
		minPos = 0
	}
	for i := insideIdx; i >= minPos; i-- {
		if s[i] != '{' {
			continue
		}
		if rawObj, ok := balancedDelimiterSlice(s, i, '{', '}'); ok && i+len(rawObj) > insideIdx {
			return rawObj, true
		}
	}
	return "", false
}

func decodeGoatRowsWithRefs(rawRows []json.RawMessage) []ccGoatRow {
	parsed := make([]any, len(rawRows))
	for i, raw := range rawRows {
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			parsed[i] = v
		}
	}

	out := make([]ccGoatRow, 0, len(parsed))
	for i := range parsed {
		resolved := resolveFlightRefs(parsed[i], parsed, 0)
		b, err := json.Marshal(resolved)
		if err != nil {
			continue
		}
		var row ccGoatRow
		if err := json.Unmarshal(b, &row); err == nil && strings.TrimSpace(row.Name) != "" {
			out = append(out, row)
		}
	}
	return out
}

func resolveFlightRefs(val any, rows []any, depth int) any {
	if depth > ccMaxFlightRefDepth {
		return val
	}
	switch v := val.(type) {
	case string:
		if m := flightRowRefRe.FindStringSubmatch(v); m != nil {
			idx, err := strconv.Atoi(m[1])
			if err != nil || idx < 0 || idx >= len(rows) {
				return nil
			}
			target := rows[idx]
			if m[2] != "" {
				for _, seg := range strings.Split(m[2], ":") {
					target = stepFlightField(target, rows, seg, depth+1)
					if target == nil {
						return nil
					}
				}
			}
			return resolveFlightRefs(target, rows, depth+1)
		}
		return v
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = resolveFlightRefs(item, rows, depth)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = resolveFlightRefs(item, rows, depth)
		}
		return out
	default:
		return val
	}
}

func stepFlightField(node any, rows []any, seg string, depth int) any {
	node = resolveFlightRefs(node, rows, depth)
	switch typed := node.(type) {
	case map[string]any:
		return typed[seg]
	case []any:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(typed) {
			return nil
		}
		return typed[idx]
	default:
		return nil
	}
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

func extractOlderModelRows(corpora []string) []ccOlderModelRow {
	const key = `"older-models"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			absIdx := from + idx
			if objRaw, ok := findEnclosingJSONObject(corpus, absIdx, 4096); ok {
				var block struct {
					ID       string            `json:"id"`
					Children []json.RawMessage `json:"children"`
				}
				if err := json.Unmarshal([]byte(objRaw), &block); err == nil && block.ID == "older-models" {
					if rows := findRowsInFlightChildren(block.Children); len(rows) > 0 {
						return rows
					}
				}
			}
			from = absIdx + len(key)
		}
	}
	return nil
}

func findRowsInFlightChildren(children []json.RawMessage) []ccOlderModelRow {
	for _, child := range children {
		b := bytes.TrimSpace(child)
		if len(b) == 0 {
			continue
		}
		if b[0] == '{' {
			var holder struct {
				Rows     []ccOlderModelRow `json:"rows"`
				Children []json.RawMessage `json:"children"`
			}
			if err := json.Unmarshal(b, &holder); err == nil {
				if len(holder.Rows) > 0 {
					return holder.Rows
				}
				if len(holder.Children) > 0 {
					if rows := findRowsInFlightChildren(holder.Children); len(rows) > 0 {
						return rows
					}
				}
			}
		} else if b[0] == '[' {
			var nested []json.RawMessage
			if err := json.Unmarshal(b, &nested); err == nil {
				if rows := findRowsInFlightChildren(nested); len(rows) > 0 {
					return rows
				}
			}
		}
	}
	return nil
}

func parseCreditsUSD(raw string) float64 {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "$", ""))
	if val, err := strconv.ParseFloat(cleaned, 64); err == nil && val > 0 {
		return val
	}
	return ccFallbackCreditUSD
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
		m := Round3(exactMonth)
		w := Round3(exactMonth * weeklyFrac)
		h := Round3(exactMonth * fiveHourFrac)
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

func trimmedOrDefault(s, fallback string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return fallback
}
