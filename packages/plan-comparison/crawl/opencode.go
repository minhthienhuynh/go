package crawl

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"plancomparison/models"
)

// WindowEstimates holds parsed per-window request allowances for a plan.
type WindowEstimates struct {
	Per5h    *float64
	PerWeek  *float64
	PerMonth *float64
}

// OpenCodeEstimateRow represents a parsed model row from the OpenCode Console HTML table.
type OpenCodeEstimateRow struct {
	Name   string
	ByPlan map[string]WindowEstimates
}

// OpenCodeAPIResult holds parsed paid models, pricing tiers, and Go plan monthly limits from the OpenCode API.
type OpenCodeAPIResult struct {
	Models        []models.AIModel
	Pricing       []models.ModelPricing
	MonthlyLimits map[string]map[string]float64
}

var openCodePlanKeyToID = map[string]string{
	"go":      "oc-go",
	"go-plus": "oc-go-plus",
}

var vendorPrefixMap = map[string]string{
	"deepseek":   "DeepSeek",
	"alibaba":    "Alibaba",
	"tencent":    "Tencent",
	"xiaomi":     "Xiaomi",
	"zhipuai":    "Z.ai",
	"moonshotai": "Moonshot AI",
	"meituan":    "Meituan",
	"minimax":    "MiniMax",
	"openai":     "OpenAI",
	"google":     "Google",
	"anthropic":  "Anthropic",
	"xai":        "xAI",
	"meta":       "Meta",
	"stepfun":    "StepFun",
}

var (
	nonAlnumRunRe   = regexp.MustCompile(`[^a-z0-9]+`)
	parentheticalRe = regexp.MustCompile(`\([^)]*\)`)
	badgeSuffixRe   = regexp.MustCompile(`(?:\s+(?i:new)|(?-i:New|NEW)|\s+(?i:limited).*|(?-i:Limited).*)$`)
	numberCleanRe   = regexp.MustCompile(`[\$,\s]+`)
)

// NormalizeName lowercases a model name and collapses non-alphanumeric runs to single spaces.
func NormalizeName(name string) string {
	return strings.TrimSpace(nonAlnumRunRe.ReplaceAllString(strings.ToLower(name), " "))
}

// MatchName strips parenthetical qualifiers before normalizing for cross-source joins.
func MatchName(name string) string {
	return NormalizeName(parentheticalRe.ReplaceAllString(name, " "))
}

var vendorKeywords = []struct {
	substr string
	vendor string
}{
	{"deepseek", "DeepSeek"},
	{"qwen", "Alibaba"},
	{"glm", "Z.ai"},
	{"kimi", "Moonshot AI"},
	{"mimo", "Xiaomi"},
	{"minimax", "MiniMax"},
	{"hy3", "Tencent"},
	{"hy4", "Tencent"},
	{"longcat", "Meituan"},
	{"grok", "xAI"},
	{"claude", "Anthropic"},
	{"gemini", "Google"},
	{"gpt", "OpenAI"},
	{"step", "StepFun"},
	{"muse", "Meta"},
}

func opencodeVendor(canonicalID *string, name string) *string {
	if canonicalID != nil {
		if slash := strings.IndexByte(*canonicalID, '/'); slash > 0 {
			prefix := strings.ToLower(strings.TrimSpace((*canonicalID)[:slash]))
			if prefix != "" {
				if mapped, ok := vendorPrefixMap[prefix]; ok {
					return &mapped
				}
				fallback := strings.ToUpper(prefix[:1]) + prefix[1:]
				return &fallback
			}
		}
	}

	lower := strings.ToLower(name)
	for _, entry := range vendorKeywords {
		if strings.Contains(lower, entry.substr) {
			v := entry.vendor
			return &v
		}
	}
	return nil
}

type openCodeAPIEnvelope struct {
	Data []openCodeAPIItem `json:"data"`
}

type openCodeAPIItem struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	CanonicalID  *string               `json:"canonical_id"`
	Family       *string               `json:"family"`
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
}

// ParseOpenCodeAPI parses the OpenCode Go inference models JSON payload, keeping
// only paid models (at least one tracked Go plan limit > 0) and emitting standard
// and multiplier pricing tiers.
func ParseOpenCodeAPI(payload []byte) (OpenCodeAPIResult, error) {
	var env openCodeAPIEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return OpenCodeAPIResult{}, err
	}

	res := OpenCodeAPIResult{
		MonthlyLimits: make(map[string]map[string]float64),
	}

	for _, item := range env.Data {
		if item.Go == nil || len(item.Go.MonthlyUsage) == 0 {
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

		modelID := strings.TrimSpace(item.ID)
		if modelID == "" {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = modelID
		}

		var inputRate, outputRate, cacheReadRate float64
		var cacheWriteRate *float64
		if item.Cost != nil && item.Cost.Text != nil {
			if item.Cost.Text.Input != nil {
				if item.Cost.Text.Input.Price != nil {
					inputRate = *item.Cost.Text.Input.Price
				}
				if item.Cost.Text.Input.Cache != nil {
					if item.Cost.Text.Input.Cache.Read != nil {
						cacheReadRate = *item.Cost.Text.Input.Cache.Read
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
		res.Pricing = append(res.Pricing, models.ModelPricing{
			ProviderID: "opencode",
			ModelID:    modelID,
			Tier:       "standard",
			Input:      inputRate,
			Output:     outputRate,
			CacheRead:  cacheReadRate,
			CacheWrite: cacheWriteRate,
		})

		seenTiers := map[string]bool{"standard": true}
		if item.Cost != nil {
			for _, mult := range item.Cost.Multipliers {
				if !(mult.Factor > 0) || mult.Factor == 1 || math.IsNaN(mult.Factor) || math.IsInf(mult.Factor, 0) {
					continue
				}
				schedule := formatMultiplierSchedule(mult.When)
				if schedule == "" {
					continue
				}
				tier := "peak"
				if mult.Factor < 1 {
					tier = "off_peak"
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
				res.Pricing = append(res.Pricing, models.ModelPricing{
					ProviderID:   "opencode",
					ModelID:      modelID,
					Tier:         tier,
					PeakSchedule: &schedCopy,
					Input:        roundScaledRate(inputRate * mult.Factor),
					Output:       roundScaledRate(outputRate * mult.Factor),
					CacheRead:    roundScaledRate(cacheReadRate * mult.Factor),
					CacheWrite:   scaledCacheWrite,
				})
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
			Slug:              slugFromModelID(modelID),
			Name:              name,
			Vendor:            opencodeVendor(item.CanonicalID, name),
			Family:            trimmedStringPtr(item.Family),
			ContextWindow:     int64PtrFromFloatPtr(rawContext),
			OutputLimit:       int64PtrFromFloatPtr(rawOutput),
			SupportsText:      true,
			SupportsVision:    supportsVision,
			SupportsReasoning: supportsReasoning,
			ReleaseDate:       normalizeReleaseDate(item.ReleaseDate),
		})
	}

	return res, nil
}

func normalizeReleaseDate(s *string) *string {
	trimmed := trimmedStringPtr(s)
	if trimmed == nil || len(*trimmed) < 10 {
		return nil
	}
	date := (*trimmed)[:10]
	if !releaseDateRe.MatchString(date) {
		return nil
	}
	return &date
}

func slugFromModelID(modelID string) string {
	trimmed := strings.TrimPrefix(modelID, "opencode/")
	slug := nonAlnumRunRe.ReplaceAllString(strings.ToLower(trimmed), "-")
	return strings.Trim(slug, "-")
}

func trimmedStringPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

func int64PtrFromFloatPtr(f *float64) *int64 {
	if f == nil || math.IsNaN(*f) || math.IsInf(*f, 0) {
		return nil
	}
	v := int64(*f)
	return &v
}

func roundScaledRate(v float64) float64 {
	return math.Round(v*1e9) / 1e9
}

var dayOrder = map[string]int{
	"mon": 0, "tue": 1, "wed": 2, "thu": 3, "fri": 4, "sat": 5, "sun": 6,
}

var dayLabels = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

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

// ParseOpenCodeConsoleHTML parses per-model request estimates from OpenCode Go
// Console HTML (td[data-allowance-type="requests"] layout).
func ParseOpenCodeConsoleHTML(htmlStr string) []OpenCodeEstimateRow {
	if strings.TrimSpace(htmlStr) == "" {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(htmlStr))
	if err != nil {
		return nil
	}

	return parseModernConsoleTable(doc)
}

func parseModernConsoleTable(doc *html.Node) []OpenCodeEstimateRow {
	tables := findElementsByTag(doc, "table")
	for _, table := range tables {
		if findFirstElement(table, func(n *html.Node) bool {
			return attrVal(n, "data-allowance-type") == "requests"
		}) == nil {
			continue
		}

		trs := findElementsByTag(table, "tr")
		if len(trs) <= 1 {
			continue
		}
		var rows []OpenCodeEstimateRow
		for _, tr := range trs[1:] {
			th := findFirstByTag(tr, "th")
			reqTD := findFirstElement(tr, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "td" && attrVal(n, "data-allowance-type") == "requests"
			})
			if th == nil || reqTD == nil {
				continue
			}

			rawName := nodeText(th)
			if sp := findFirstByTag(th, "span"); sp != nil {
				rawName = nodeText(sp)
			}
			name := strings.TrimSpace(badgeSuffixRe.ReplaceAllString(rawName, ""))
			if name == "" {
				continue
			}

			byPlan := make(map[string]WindowEstimates, len(openCodePlanKeyToID))
			for rawKey, planID := range openCodePlanKeyToID {
				if est, ok := extractPlanWindowEstimates(reqTD, rawKey); ok {
					byPlan[planID] = est
				}
			}
			if len(byPlan) == 0 {
				continue
			}
			rows = append(rows, OpenCodeEstimateRow{
				Name:   name,
				ByPlan: byPlan,
			})
		}
		if len(rows) > 0 {
			return rows
		}
	}
	return nil
}

func extractPlanWindowEstimates(reqTD *html.Node, dataPlan string) (WindowEstimates, bool) {
	planEl := findFirstElement(reqTD, func(n *html.Node) bool {
		return attrVal(n, "data-plan") == dataPlan
	})
	if planEl == nil {
		return WindowEstimates{}, false
	}
	reqText := nodeText(planEl)
	if cur := findFirstElement(planEl, func(n *html.Node) bool {
		return attrVal(n, "data-layer") == "current-value"
	}); cur != nil {
		reqText = nodeText(cur)
	}

	per5h := toNumber(reqText)
	if per5h == nil {
		return WindowEstimates{}, false
	}
	perWeek := Round3(*per5h * 2.5)
	perMonth := Round3(*per5h * 5.0)
	return WindowEstimates{
		Per5h:    per5h,
		PerWeek:  &perWeek,
		PerMonth: &perMonth,
	}, true
}

func toNumber(raw string) *float64 {
	cleaned := numberCleanRe.ReplaceAllString(raw, "")
	if cleaned == "" || cleaned == "-" || cleaned == "—" || cleaned == "$undefined" || cleaned == "undefined" {
		return nil
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func findElementsByTag(root *html.Node, tag string) []*html.Node {
	return findElements(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == tag
	})
}

func findFirstByTag(root *html.Node, tag string) *html.Node {
	return findFirstElement(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == tag
	})
}

func findElements(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n != root && pred(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func findFirstElement(root *html.Node, pred func(*html.Node) bool) *html.Node {
	var walk func(*html.Node) *html.Node
	walk = func(n *html.Node) *html.Node {
		if n != root && pred(n) {
			return n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if found := walk(c); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(root)
}

func attrVal(n *html.Node, key string) string {
	if n.Type != html.ElementNode {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
