package opendesign

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"plancomparison/crawl"
	"plancomparison/crawl/modelmap"
	"plancomparison/models"
)

const (
	kimiFlashID = "kimi-k3.2-flash"
	kimiEcoID   = "kimi-k3.2-flash-eco"
)

var goModelOrder = []string{
	"deepseek-v4-pro",
	"kimi-k2.7-code",
	"hy4-flash",
	"hy4-preview",
	"claude-haiku-5-5",
	"mimo-v2.6-pro",
	"gpt-6-luna",
	"minimax-m4",
	"minimax-m3.1-flash",
	"glm-5.3-flash",
	"hy4.1-flash",
	"deepseek-v4-flash-vision-exp",
	"mimo-v2.6-flash",
	"deepseek-v4-flash",
	"kimi-k3.2-flash",
	"kimi-k3.2-flash-eco",
	"deepseek-v4.1-flash-1214",
	"deepseek-v4.1-flash-economy",
}

var usageKeyToID = map[string]string{
	"deepseek-v4-1-flash":     "deepseek-v4.1-flash-1214",
	"kimi-k3-2-flash":         "kimi-k3.2-flash",
	"kimi-k3-2-flash-eco":     "kimi-k3.2-flash-eco",
	"glm-5-3-flash":           "glm-5.3-flash",
	"hy4-1-flash":             "hy4.1-flash",
	"claude-haiku-5-5":        "claude-haiku-5-5",
	"minimax-m3-1-flash":      "minimax-m3.1-flash",
	"mimo-v2-6-pro":           "mimo-v2.6-pro",
	"mimo-v2-6-flash":         "mimo-v2.6-flash",
	"kimi-k2-7-code":          "kimi-k2.7-code",
	"deepseek-v4-1-flash-eco": "deepseek-v4.1-flash-economy",
}

type routerModel struct {
	name      string
	input     float64
	output    float64
	cacheRead float64
	context   *int64
	vision    bool
	reasoning bool
}

type usageRow struct {
	name       string
	credits    float64
	estPerWeek float64
}

func emptyResult() error {
	return fmt.Errorf("opendesign: %w", crawl.ErrEmptyCrawlResult)
}

// buildProviderData parses OpenDesign's Go usage table and Router models
// catalog into od-go models, monthly credits, native request estimates, and
// per-model token pricing. Kimi K3.2 Flash Eco is absent from Router, so it
// inherits Kimi K3.2 Flash metadata and pricing unless Router publishes its own row.
func buildProviderData(usageHTML, modelsHTML []byte, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	usageRows, usageGaps, err := parseUsageRows(usageHTML)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	routerRows, err := parseRouterModels(modelsHTML)
	if err != nil {
		return models.ProviderSyncData{}, err
	}

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = crawl.OpenDesignPricingURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()

	provider := models.DefaultOpenDesignProvider()
	plan := models.DefaultOpenDesignGoPlan()

	outModels := make([]models.AIModel, 0, len(goModelOrder))
	pricing := make([]models.ModelPricing, 0, len(goModelOrder))
	estimates := make([]models.PlanModelEstimate, 0, len(goModelOrder))
	gaps := usageGaps

	for _, id := range goModelOrder {
		usage, hasUsage := usageRows[id]
		if !hasUsage || usage.credits <= 0 || usage.estPerWeek <= 0 {
			return models.ProviderSyncData{}, emptyResult()
		}

		router, hasRouter := routerRows[id]
		if !hasRouter && id == kimiEcoID {
			if parent, ok := routerRows[kimiFlashID]; ok {
				router = parent
				router.name = usage.name
				hasRouter = true
			}
		}
		if !hasRouter || router.input <= 0 || router.output <= 0 || router.cacheRead <= 0 {
			return models.ProviderSyncData{}, emptyResult()
		}

		aiModel := models.AIModel{
			ID:                id,
			Slug:              models.SlugFromCanonicalID(id),
			Name:              router.name,
			SupportsText:      true,
			SupportsVision:    router.vision,
			SupportsReasoning: router.reasoning,
		}
		if router.context != nil {
			ctxWin := *router.context
			aiModel.ContextWindow = &ctxWin
		}
		outModels = append(outModels, aiModel)

		pricing = append(pricing, models.ModelPricing{
			ProviderID: provider.ID,
			ModelID:    id,
			Tier:       models.TierStandard,
			Input:      router.input,
			Output:     router.output,
			CacheRead:  router.cacheRead,
		})

		estPerWeek := usage.estPerWeek
		estPerMonth := estPerWeek * 4
		src := sourceURL
		tsCopy := ts
		estimates = append(estimates, models.PlanModelEstimate{
			PlanID:            plan.ID,
			ModelID:           id,
			MonthlyCreditsUSD: usage.credits,
			EstPerWeek:        &estPerWeek,
			EstPerMonth:       &estPerMonth,
			SourceURL:         &src,
			FetchedAt:         &tsCopy,
		})
	}

	return models.ProviderSyncData{
		Provider:    provider,
		Plans:       []models.Plan{plan},
		Models:      outModels,
		Pricing:     pricing,
		PlanModels:  estimates,
		MappingGaps: dedupeGaps(gaps),
	}, nil
}

func dedupeGaps(gaps []models.ModelMapGap) []models.ModelMapGap {
	seen := make(map[models.ModelMapGap]struct{}, len(gaps))
	out := make([]models.ModelMapGap, 0, len(gaps))
	for _, gap := range gaps {
		if _, ok := seen[gap]; ok {
			continue
		}
		seen[gap] = struct{}{}
		out = append(out, gap)
	}
	return out
}

func parseUsageRows(usageHTML []byte) (map[string]usageRow, []models.ModelMapGap, error) {
	doc, err := html.Parse(bytes.NewReader(usageHTML))
	if err != nil {
		return nil, nil, emptyResult()
	}
	section := findUsageSection(doc)
	if section == nil {
		return nil, nil, emptyResult()
	}

	rows := map[string]usageRow{}
	var gaps []models.ModelMapGap
	var rowNodes []*html.Node
	walk(section, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "dpu-row") {
			rowNodes = append(rowNodes, n)
		}
	})

	for _, row := range rowNodes {
		if hasClass(row, "dpu-head") || hasClass(row, "dpu-axis") {
			continue
		}
		if hasAttr(row, "hidden") || hasAttr(row, "data-deepseek-valley-row") {
			continue
		}
		usageModel, _ := attrVal(row, "data-usage-model")
		if strings.Contains(usageModel, ":valley") {
			continue
		}

		var rawKey string
		switch {
		case usageModel != "":
			rawKey = strings.SplitN(usageModel, ":", 2)[0]
		default:
			if yearEnd, ok := attrVal(row, "data-year-end-coding-model"); ok && yearEnd != "" {
				rawKey = strings.SplitN(yearEnd, ":", 2)[0]
			} else if hasAttr(row, "data-eco-usage-row") {
				rawKey = "deepseek-v4-1-flash-eco"
			} else {
				return nil, nil, emptyResult()
			}
		}

		modelID := usageKeyToID[rawKey]
		if modelID == "" {
			modelID = rawKey
		}
		if !isGoModel(modelID) {
			if !modelmap.IsMapped("opendesign", rawKey) {
				gaps = append(gaps, models.ModelMapGap{Provider: "opendesign", RawID: rawKey})
			}
			continue
		}
		if _, dup := rows[modelID]; dup {
			return nil, nil, emptyResult()
		}

		name := ""
		walk(row, func(n *html.Node) {
			if name == "" && n.Type == html.ElementNode && n.Data == "strong" {
				name = strings.TrimSpace(textOf(n))
			}
		})
		if name == "" {
			return nil, nil, emptyResult()
		}

		var goValues []string
		walk(row, func(n *html.Node) {
			if n.Type != html.ElementNode {
				return
			}
			if v, ok := attrVal(n, "data-usage-value"); ok && v == "go" {
				goValues = append(goValues, strings.TrimSpace(textOf(n)))
			}
		})
		if len(goValues) != 2 {
			return nil, nil, emptyResult()
		}
		var estimateRaw, creditRaw string
		for _, raw := range goValues {
			if strings.HasPrefix(raw, "$") {
				if creditRaw != "" {
					return nil, nil, emptyResult()
				}
				creditRaw = raw
				continue
			}
			if estimateRaw != "" {
				return nil, nil, emptyResult()
			}
			estimateRaw = raw
		}
		if estimateRaw == "" || creditRaw == "" {
			return nil, nil, emptyResult()
		}

		credits, err := parsePrice(creditRaw)
		if err != nil || credits <= 0 {
			return nil, nil, emptyResult()
		}
		estPerWeek, err := parsePrice(estimateRaw)
		if err != nil || estPerWeek <= 0 {
			return nil, nil, emptyResult()
		}
		rows[modelID] = usageRow{name: name, credits: credits, estPerWeek: estPerWeek}
	}

	if len(rows) != len(goModelOrder) {
		return nil, nil, emptyResult()
	}
	return rows, gaps, nil
}

func parseRouterModels(modelsHTML []byte) (map[string]routerModel, error) {
	doc, err := html.Parse(bytes.NewReader(modelsHTML))
	if err != nil {
		return nil, emptyResult()
	}

	out := map[string]routerModel{}
	seenTags := map[string]string{}
	var parseErr error
	walk(doc, func(n *html.Node) {
		if parseErr != nil || n.Type != html.ElementNode {
			return
		}
		rawID, hasID := attrVal(n, "data-id")
		if !hasID || strings.TrimSpace(rawID) == "" {
			return
		}
		id := modelmap.Canonical("opendesign", strings.TrimSpace(rawID))
		if !isGoModel(id) {
			return
		}
		typ, _ := attrVal(n, "data-type")
		if typ != "llm" {
			return
		}
		if prevTag, seen := seenTags[id]; seen {
			if prevTag == n.Data {
				parseErr = emptyResult()
			}
			return
		}

		name, _ := attrVal(n, "data-name")
		name = strings.TrimSpace(name)
		if name == "" {
			parseErr = emptyResult()
			return
		}

		inputRaw, outputRaw, cacheRaw, ok := extractRouterPrices(n)
		if !ok {
			parseErr = emptyResult()
			return
		}
		input, errIn := parsePrice(inputRaw)
		cacheRead, errCache := parsePrice(cacheRaw)
		if errIn != nil || errCache != nil || input <= 0 || cacheRead <= 0 {
			parseErr = emptyResult()
			return
		}
		output, errOut := parsePrice(outputRaw)
		if errOut != nil || output <= 0 {
			parseErr = emptyResult()
			return
		}

		var contextWindow *int64
		if rawCtx, ok := attrVal(n, "data-context"); ok && strings.TrimSpace(rawCtx) != "" {
			ctx, err := strconv.ParseInt(strings.TrimSpace(rawCtx), 10, 64)
			if err != nil || ctx <= 0 {
				parseErr = emptyResult()
				return
			}
			contextWindow = &ctx
		}

		reasoningRaw, _ := attrVal(n, "data-reasoning")
		modsRaw, _ := attrVal(n, "data-input-mods")
		vision := false
		for _, mod := range strings.Split(modsRaw, ",") {
			if strings.TrimSpace(mod) == "image" {
				vision = true
			}
		}

		seenTags[id] = n.Data
		out[id] = routerModel{
			name:      name,
			input:     input,
			output:    output,
			cacheRead: cacheRead,
			context:   contextWindow,
			vision:    vision,
			reasoning: strings.TrimSpace(reasoningRaw) == "1",
		}
	})

	if parseErr != nil {
		return nil, parseErr
	}
	for _, id := range goModelOrder {
		if _, ok := out[id]; !ok && id != kimiEcoID {
			return nil, emptyResult()
		}
	}
	return out, nil
}

// extractRouterPrices reads the Router's un-discounted list prices from a
// model row. Discounted rows show list values in price-orig beside price-eff;
// non-discounted rows show them in price-plain.
func extractRouterPrices(row *html.Node) (input, output, cache string, ok bool) {
	if meta := findDescendantWithClass(row, "model-row-meta"); meta != nil {
		inNode := findMetaPriceNode(meta, "in")
		outNode := findMetaPriceNode(meta, "out")
		cacheNode := findMetaPriceNode(meta, "cache")
		if inNode != nil && outNode != nil && cacheNode != nil {
			inRaw, okIn := priceFromNode(inNode)
			outRaw, okOut := priceFromNode(outNode)
			cacheRaw, okCache := priceFromNode(cacheNode)
			if okIn && okOut && okCache {
				return inRaw, outRaw, cacheRaw, true
			}
		}
	}

	var stacks []*html.Node
	walk(row, func(n *html.Node) {
		if n.Type == html.ElementNode && hasClass(n, "price-stack") {
			stacks = append(stacks, n)
		}
	})
	if len(stacks) >= 2 {
		inOutRaw, okInOut := priceFromNode(stacks[0])
		cacheRaw, okCache := priceFromNode(stacks[1])
		if okInOut && okCache {
			parts := strings.SplitN(inOutRaw, "/", 2)
			if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && strings.TrimSpace(parts[1]) != "" {
				return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), cacheRaw, true
			}
		}
	}
	return "", "", "", false
}

func findMetaPriceNode(meta *html.Node, part string) *html.Node {
	var found *html.Node
	walk(meta, func(n *html.Node) {
		if found != nil || n.Type != html.ElementNode || n.Data != "span" || !hasClass(n, "mono-val") {
			return
		}
		txt := strings.Join(strings.Fields(textOf(n)), " ")
		if strings.HasSuffix(txt, " "+part) {
			found = n
		}
	})
	return found
}

func priceFromNode(n *html.Node) (string, bool) {
	for _, cls := range []string{"price-orig", "price-plain", "price-eff"} {
		if node := findDescendantWithClass(n, cls); node != nil {
			return strings.TrimSpace(textOf(node)), true
		}
	}
	return "", false
}

func findUsageSection(doc *html.Node) *html.Node {
	var found *html.Node
	walk(doc, func(n *html.Node) {
		if found != nil || n.Type != html.ElementNode || n.Data != "section" {
			return
		}
		if !hasAttr(n, "data-design-plan-usage") {
			return
		}
		if tier, _ := attrVal(n, "data-tier"); tier != "go" {
			return
		}
		found = n
	})
	return found
}

func parsePrice(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSpace(strings.TrimSuffix(s, " out"))
	if idx := strings.Index(s, "("); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimSuffix(s, "/M")
	if s == "" {
		return 0, fmt.Errorf("empty price")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid price %q", raw)
	}
	return v, nil
}

func isGoModel(id string) bool {
	for _, candidate := range goModelOrder {
		if candidate == id {
			return true
		}
	}
	return false
}

func hasAttr(n *html.Node, key string) bool {
	_, ok := attrVal(n, key)
	return ok
}

func attrVal(n *html.Node, key string) (string, bool) {
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, class string) bool {
	val, ok := attrVal(n, "class")
	if !ok {
		return false
	}
	for _, field := range strings.Fields(val) {
		if field == class {
			return true
		}
	}
	return false
}

func findDescendantWithClass(root *html.Node, class string) *html.Node {
	var found *html.Node
	walk(root, func(n *html.Node) {
		if found != nil || n == root || n.Type != html.ElementNode {
			return
		}
		if hasClass(n, class) {
			found = n
		}
	})
	return found
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var collect func(*html.Node)
	collect = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(n)
	return b.String()
}

func walk(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		walk(child, fn)
	}
}
