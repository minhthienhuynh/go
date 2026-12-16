package opencode

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"plancomparison/models"
)

// OpenCodeBaseRates holds a model's standard API list rates for estimate
// computation. CacheRead stays nil when the API omits cache.read so estimates
// fall back to the input rate like the Console script.
type OpenCodeBaseRates struct {
	APIID     string
	Input     float64
	Output    float64
	CacheRead *float64
}

// OpenCodeAPIResult holds parsed paid models, pricing tiers, and Go plan monthly limits from the OpenCode API.
type OpenCodeAPIResult struct {
	Models        []models.AIModel
	Pricing       []models.ModelPricing
	MonthlyLimits map[string]map[string]float64
	BaseRates     map[string]OpenCodeBaseRates
	GoRequests    map[string]float64
}

var openCodePlanKeyToID = map[string]string{
	"go":      "oc-go",
	"go-plus": "oc-go-plus",
}

type openCodeAPIEnvelope struct {
	Data []openCodeAPIItem `json:"data"`
}

type openCodeAPIItem struct {
	ID           string                `json:"id"`
	Type         string                `json:"type"`
	Name         string                `json:"name"`
	CanonicalID  *string               `json:"canonical_id"`
	ReleaseDate  *string               `json:"release_date"`
	Modalities   *openCodeModalities   `json:"modalities"`
	Capabilities *openCodeCapabilities `json:"capabilities"`
	Limit        *openCodeLimit        `json:"limit"`
	Cost         *openCodeCost         `json:"cost"`
	Go           *openCodeGoConfig     `json:"go"`
}

type openCodeModalities struct {
	Input []string `json:"input"`
}

type openCodeCapabilities struct {
	Reasoning *struct {
		Supported bool `json:"supported"`
	} `json:"reasoning"`
}

type openCodeLimit struct {
	Context *float64 `json:"context"`
	Output  *float64 `json:"output"`
}

type openCodeCost struct {
	Text        *openCodeCostText    `json:"text"`
	Multipliers []openCodeMultiplier `json:"multipliers"`
}

type openCodeCostText struct {
	Input *struct {
		Price *float64 `json:"price"`
		Cache *struct {
			Read  *float64            `json:"read"`
			Write *flexibleCacheWrite `json:"write"`
		} `json:"cache"`
	} `json:"input"`
	Output *struct {
		Price *float64 `json:"price"`
	} `json:"output"`
}

// flexibleCacheWrite handles OpenCode API's cache.write field which can be
// either a scalar number (0.125) or a TTL map ({"30m": 0.25, "12h": 0.5}).
type flexibleCacheWrite struct {
	Value *float64
}

func (f *flexibleCacheWrite) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		f.Value = nil
		return nil
	}
	var scalar float64
	if err := json.Unmarshal(trimmed, &scalar); err == nil {
		f.Value = &scalar
		return nil
	}
	var tiers map[string]float64
	if err := json.Unmarshal(trimmed, &tiers); err != nil {
		return err
	}
	for _, key := range []string{"5m", "15m", "30m", "1h"} {
		if v, ok := tiers[key]; ok {
			val := v
			f.Value = &val
			return nil
		}
	}
	var chosen *float64
	for _, v := range tiers {
		if chosen == nil || (v > 0 && (*chosen == 0 || v < *chosen)) {
			val := v
			chosen = &val
		}
	}
	f.Value = chosen
	return nil
}

type openCodeMultiplier struct {
	When   *openCodeWhenClause `json:"when"`
	Factor float64             `json:"factor"`
}

type openCodeUTCDays struct {
	In []string `json:"in"`
}

type openCodeUTCHours struct {
	Gte string `json:"gte"`
	Gt  string `json:"gt"`
	Lte string `json:"lte"`
	Lt  string `json:"lt"`
}

type openCodeWhenClause struct {
	UTCDays  *openCodeUTCDays     `json:"utc_days"`
	UTCHours *openCodeUTCHours    `json:"utc_hours"`
	Any      []openCodeWhenClause `json:"any"`
	All      []openCodeWhenClause `json:"all"`
}

type openCodeGoConfig struct {
	MonthlyUsage map[string]*float64 `json:"monthly_usage"`
	Requests     *float64            `json:"requests"`
}

// ParseOpenCodeAPI parses the OpenCode Go inference models JSON payload, keeping
// only paid chat models (at least one tracked Go plan limit > 0) and emitting
// standard and multiplier pricing tiers.
func ParseOpenCodeAPI(payload []byte) (OpenCodeAPIResult, error) {
	var env openCodeAPIEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return OpenCodeAPIResult{}, err
	}

	res := OpenCodeAPIResult{
		MonthlyLimits: make(map[string]map[string]float64),
		BaseRates:     make(map[string]OpenCodeBaseRates),
		GoRequests:    make(map[string]float64),
	}

	type ocCandidate struct {
		item       openCodeAPIItem
		modelID    string
		idBare     string
		planLimits map[string]float64
	}
	var candidates []ocCandidate
	for _, item := range env.Data {
		if item.Type != "chat" || item.Go == nil || item.Go.MonthlyUsage == nil {
			continue
		}
		planLimits := make(map[string]float64)
		for rawKey, planID := range openCodePlanKeyToID {
			if rawLim := item.Go.MonthlyUsage[rawKey]; rawLim != nil && *rawLim > 0 {
				planLimits[planID] = *rawLim
			}
		}
		if len(planLimits) == 0 {
			continue
		}

		idBare := models.BareLowerID(item.ID)
		modelID := idBare
		if item.CanonicalID != nil {
			if cb := models.BareLowerID(*item.CanonicalID); cb != "" {
				modelID = cb
			}
		}
		if modelID == "" {
			continue
		}
		candidates = append(candidates, ocCandidate{item: item, modelID: modelID, idBare: idBare, planLimits: planLimits})
	}

	// Canonical IDs identify shared weights, and one payload can list multiple
	// paid SKUs for the same weights (for example a "Fast" serving variant).
	// The base item (exact ID match, else the unsuffixed variant) owns the
	// canonical ID; suffixed serving variants stay under their own bare IDs so
	// their pricing and limits are kept. Non-variant route aliases collapse.
	groupOrder := make([]string, 0, len(candidates))
	groups := make(map[string][]int, len(candidates))
	for i, cand := range candidates {
		if _, ok := groups[cand.modelID]; !ok {
			groupOrder = append(groupOrder, cand.modelID)
		}
		groups[cand.modelID] = append(groups[cand.modelID], i)
	}
	selectedID := make(map[int]string, len(candidates))
	usedIDs := make(map[string]bool, len(candidates))
	for _, modelID := range groupOrder {
		usedIDs[modelID] = true
	}
	for _, modelID := range groupOrder {
		idxs := groups[modelID]
		owner := idxs[0]
		for _, idx := range idxs {
			if candidates[idx].idBare == modelID {
				owner = idx
				break
			}
		}
		if candidates[owner].idBare != modelID {
			for _, idx := range idxs {
				if !isServingVariantID(candidates[idx].idBare) {
					owner = idx
					break
				}
			}
		}
		selectedID[owner] = modelID
		for _, idx := range idxs {
			if idx == owner {
				continue
			}
			idBare := candidates[idx].idBare
			if idBare == "" || usedIDs[idBare] || !isServingVariantID(idBare) {
				continue
			}
			selectedID[idx] = idBare
			usedIDs[idBare] = true
		}
	}

	for i, cand := range candidates {
		modelID, keep := selectedID[i]
		if !keep {
			continue
		}
		item := cand.item
		planLimits := cand.planLimits
		apiID := strings.TrimSpace(item.ID)
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = apiID
		}

		var inputRate, outputRate, cacheReadRate float64
		var cacheReadPtr *float64
		var cacheWriteRate *float64
		if item.Cost != nil && item.Cost.Text != nil {
			if item.Cost.Text.Input != nil {
				if item.Cost.Text.Input.Price != nil {
					inputRate = *item.Cost.Text.Input.Price
				}
				if item.Cost.Text.Input.Cache != nil {
					if item.Cost.Text.Input.Cache.Read != nil {
						cacheReadRate = *item.Cost.Text.Input.Cache.Read
						readCopy := cacheReadRate
						cacheReadPtr = &readCopy
					}
					if item.Cost.Text.Input.Cache.Write != nil && item.Cost.Text.Input.Cache.Write.Value != nil {
						cw := *item.Cost.Text.Input.Cache.Write.Value
						cacheWriteRate = &cw
					}
				}
			}
			if item.Cost.Text.Output != nil && item.Cost.Text.Output.Price != nil {
				outputRate = *item.Cost.Text.Output.Price
			}
		}

		res.MonthlyLimits[modelID] = planLimits
		res.BaseRates[modelID] = OpenCodeBaseRates{
			APIID:     cand.idBare,
			Input:     inputRate,
			Output:    outputRate,
			CacheRead: cacheReadPtr,
		}
		if item.Go != nil && item.Go.Requests != nil {
			res.GoRequests[modelID] = *item.Go.Requests
		}
		res.Pricing = append(res.Pricing, models.ModelPricing{
			ProviderID: "opencode",
			ModelID:    modelID,
			Tier:       models.TierStandard,
			Input:      inputRate,
			Output:     outputRate,
			CacheRead:  cacheReadRate,
			CacheWrite: cacheWriteRate,
		})

		seenTiers := map[models.PricingTier]bool{models.TierStandard: true}
		if item.Cost != nil {
			for _, mult := range item.Cost.Multipliers {
				if !(mult.Factor > 0) || mult.Factor == 1 || math.IsNaN(mult.Factor) || math.IsInf(mult.Factor, 0) {
					continue
				}
				schedule := formatMultiplierSchedule(mult.When)
				if schedule == "" {
					continue
				}
				tier := models.TierPeak
				if mult.Factor < 1 {
					tier = models.TierOffPeak
				}
				if seenTiers[tier] {
					continue
				}
				seenTiers[tier] = true

				var scaledCacheWrite *float64
				if cacheWriteRate != nil {
					v := roundScaledRate(*cacheWriteRate * mult.Factor)
					scaledCacheWrite = &v
				}
				schedCopy := schedule
				priceRow := models.ModelPricing{
					ProviderID:   "opencode",
					ModelID:      modelID,
					Tier:         tier,
					PeakSchedule: &schedCopy,
					Input:        roundScaledRate(inputRate * mult.Factor),
					Output:       roundScaledRate(outputRate * mult.Factor),
					CacheRead:    roundScaledRate(cacheReadRate * mult.Factor),
					CacheWrite:   scaledCacheWrite,
				}
				if tier == models.TierPeak {
					priceRow.PeakWindows = models.NewPeakWindows(multiplierWindows(mult.When))
				}
				res.Pricing = append(res.Pricing, priceRow)
			}
		}

		var supportsVision bool
		if item.Modalities != nil {
			for _, mod := range item.Modalities.Input {
				if strings.HasPrefix(strings.ToLower(mod), "image") {
					supportsVision = true
					break
				}
			}
		}
		var supportsReasoning bool
		if item.Capabilities != nil && item.Capabilities.Reasoning != nil {
			supportsReasoning = item.Capabilities.Reasoning.Supported
		}

		var rawContext, rawOutput *float64
		if item.Limit != nil {
			rawContext = item.Limit.Context
			rawOutput = item.Limit.Output
		}

		res.Models = append(res.Models, models.AIModel{
			ID:                modelID,
			Slug:              models.SlugFromCanonicalID(modelID),
			Name:              name,
			ContextWindow:     models.Int64PtrFromFloatPtr(rawContext),
			OutputLimit:       models.Int64PtrFromFloatPtr(rawOutput),
			SupportsText:      true,
			SupportsVision:    supportsVision,
			SupportsReasoning: supportsReasoning,
			ReleaseDate:       models.NormalizeReleaseDate(item.ReleaseDate),
		})
	}

	return res, nil
}

func isServingVariantID(id string) bool {
	return len(models.BaseModelCandidates(id)) > 0
}

func roundScaledRate(v float64) float64 {
	return math.Round(v*1e9) / 1e9
}

var dayOrder = map[string]int{
	"mon": 0, "tue": 1, "wed": 2, "thu": 3, "fri": 4, "sat": 5, "sun": 6,
}

var dayLabels = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

func multiplierWindows(when *openCodeWhenClause) []models.PricingWindow {
	if when == nil {
		return nil
	}
	days := isoDays(when.UTCDays)
	if len(days) == 0 {
		days = []int{1, 2, 3, 4, 5, 6, 7}
	}
	var windows []models.PricingWindow
	for _, clause := range when.Any {
		windows = append(windows, hourWindows(clause, days)...)
	}
	if len(windows) == 0 {
		windows = hourWindows(*when, days)
	}
	return windows
}

func isoDays(raw *openCodeUTCDays) []int {
	if raw == nil {
		return nil
	}
	seen := [8]bool{}
	var days []int
	for _, value := range raw.In {
		idx, ok := dayOrder[strings.ToLower(strings.TrimSpace(value))]
		if !ok {
			continue
		}
		iso := idx + 1
		if !seen[iso] {
			seen[iso] = true
			days = append(days, iso)
		}
	}
	sort.Ints(days)
	return days
}

func hourWindows(clause openCodeWhenClause, days []int) []models.PricingWindow {
	start, end := clauseHours(clause)
	if start == "" || end == "" {
		return nil
	}
	startMinute, startOK := parseHourMinute(start)
	endMinute, endOK := parseHourMinute(end)
	if !startOK || !endOK || endMinute <= startMinute {
		return nil
	}
	return []models.PricingWindow{{
		Days:           append([]int(nil), days...),
		StartMinuteUTC: startMinute,
		EndMinuteUTC:   endMinute,
	}}
}

func clauseHours(clause openCodeWhenClause) (string, string) {
	if clause.UTCHours != nil {
		start := firstNonEmpty(clause.UTCHours.Gte, clause.UTCHours.Gt)
		end := firstNonEmpty(clause.UTCHours.Lt, clause.UTCHours.Lte)
		if start != "" || end != "" {
			return start, end
		}
	}
	var start, end string
	for _, sub := range clause.All {
		if sub.UTCHours == nil {
			continue
		}
		if start == "" {
			start = firstNonEmpty(sub.UTCHours.Gte, sub.UTCHours.Gt)
		}
		if end == "" {
			end = firstNonEmpty(sub.UTCHours.Lt, sub.UTCHours.Lte)
		}
	}
	return start, end
}

func parseHourMinute(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) < 1 || len(parts) > 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 24 {
		return 0, false
	}
	minute := 0
	if len(parts) == 2 {
		minute, err = strconv.Atoi(parts[1])
		if err != nil || minute < 0 || minute > 59 {
			return 0, false
		}
	}
	total := hour*60 + minute
	if total > 1440 {
		return 0, false
	}
	return total, true
}

func formatMultiplierSchedule(when *openCodeWhenClause) string {
	if when == nil {
		return ""
	}

	var days []string
	if when.UTCDays != nil {
		days = when.UTCDays.In
	}
	daysPart := formatUTCDays(days)

	var hourRanges []string
	for _, clause := range when.Any {
		if r := extractHourRange(clause); r != "" {
			hourRanges = append(hourRanges, r)
		}
	}
	if len(hourRanges) == 0 {
		if r := extractHourRange(*when); r != "" {
			hourRanges = append(hourRanges, r)
		}
	}

	hoursPart := strings.Join(hourRanges, ", ")
	switch {
	case daysPart != "" && hoursPart != "":
		return daysPart + " " + hoursPart + " UTC"
	case hoursPart != "":
		return hoursPart + " UTC"
	case daysPart != "":
		return daysPart + " UTC"
	default:
		return ""
	}
}

func formatUTCDays(rawDays []string) string {
	if len(rawDays) == 0 {
		return ""
	}
	seen := make([]bool, 7)
	var indices []int
	for _, d := range rawDays {
		idx, ok := dayOrder[strings.ToLower(strings.TrimSpace(d))]
		if !ok || seen[idx] {
			continue
		}
		seen[idx] = true
		indices = append(indices, idx)
	}
	if len(indices) == 0 {
		return ""
	}
	sort.Ints(indices)

	var parts []string
	for i := 0; i < len(indices); {
		start := indices[i]
		end := start
		j := i + 1
		for j < len(indices) && indices[j] == end+1 {
			end = indices[j]
			j++
		}
		runLen := j - i
		if runLen >= 3 {
			parts = append(parts, dayLabels[start]+"-"+dayLabels[end])
		} else {
			for k := i; k < j; k++ {
				parts = append(parts, dayLabels[indices[k]])
			}
		}
		i = j
	}
	return strings.Join(parts, ", ")
}

func extractHourRange(clause openCodeWhenClause) string {
	if r := formatHourBounds(clause.UTCHours); r != "" {
		return r
	}
	var start, end string
	for _, sub := range clause.All {
		if sub.UTCHours == nil {
			continue
		}
		if s := firstNonEmpty(sub.UTCHours.Gte, sub.UTCHours.Gt); s != "" {
			start = s
		}
		if e := firstNonEmpty(sub.UTCHours.Lt, sub.UTCHours.Lte); e != "" {
			end = e
		}
	}
	if start != "" && end != "" {
		return start + "-" + end
	}
	return ""
}

func formatHourBounds(h *openCodeUTCHours) string {
	if h == nil {
		return ""
	}
	start := firstNonEmpty(h.Gte, h.Gt)
	end := firstNonEmpty(h.Lt, h.Lte)
	if start != "" && end != "" {
		return start + "-" + end
	}
	return ""
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
