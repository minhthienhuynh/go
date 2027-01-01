package opendesign_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/opendesign"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

type odFixtureRow struct {
	key        string
	name       string
	routerID   string
	routerName string
	credits    string
	estPerWeek string
	input      string
	output     string
	cache      string
	listInput  string
	listOutput string
	listCache  string
	context    string
	reasoning  string
	inputMods  string
	discount   bool
}

func (r odFixtureRow) listPrices() (string, string, string) {
	if r.listInput == "" && r.listOutput == "" && r.listCache == "" {
		return r.input, r.output, r.cache
	}
	return r.listInput, r.listOutput, r.listCache
}

var odFixtureRows = []odFixtureRow{
	{key: "deepseek-v4-pro", name: "DeepSeek V4 Pro", routerID: "deepseek-v4-pro", credits: "60", estPerWeek: "3,120", input: "0.264", output: "0.792", cache: "0.0088", listInput: "1.32", listOutput: "3.96", listCache: "0.044", context: "1048000", reasoning: "1", inputMods: "text", discount: true},
	{key: "kimi-k2-7-code", name: "Kimi K2.7 Code", routerID: "kimi-k2.7-code", credits: "60", estPerWeek: "3,750", input: "0.9025", output: "3.8", cache: "0.1805", listInput: "0.95", listOutput: "4", listCache: "0.19", context: "262000", reasoning: "1", inputMods: "text,image", discount: true},
	{key: "hy4-flash", name: "Hunyuan 4 Flash", routerID: "hy4-flash", routerName: "Hunyuan Hy4 Flash", credits: "60", estPerWeek: "48,500", input: "0.0665", output: "0.26695", cache: "0.00285", listInput: "0.07", listOutput: "0.281", listCache: "0.003", context: "1048576", reasoning: "1", inputMods: "text,image", discount: true},
	{key: "hy4-preview", name: "Hy4 Preview", routerID: "hy4-preview", routerName: "Hunyuan Hy4 Preview", credits: "60", estPerWeek: "3,920", input: "0.7923", output: "2.37595", cache: "0.0399", listInput: "0.834", listOutput: "2.501", listCache: "0.042", context: "1048576", reasoning: "1", inputMods: "text", discount: true},
	{key: "claude-haiku-5-5", name: "Claude Haiku 5.5", routerID: "claude-haiku-5.5", credits: "15", estPerWeek: "5,400", input: "0.095", output: "0.475", cache: "0.0095", listInput: "0.1", listOutput: "0.5", listCache: "0.01", context: "1000000", reasoning: "1", inputMods: "text,image,file", discount: true},
	{key: "mimo-v2-6-pro", name: "MiMo V2.6 Pro", routerID: "mimo-v2.6-pro", credits: "15", estPerWeek: "6,650", input: "0.435", output: "0.87", cache: "0.0036", context: "1048576", reasoning: "1", inputMods: "text,image,audio,video"},
	{key: "gpt-6-luna", name: "GPT-6 Luna", routerID: "gpt-6-luna", credits: "15", estPerWeek: "12,100", input: "0.095", output: "0.475", cache: "0.0095", listInput: "0.1", listOutput: "0.5", listCache: "0.01", context: "1050000", reasoning: "1", inputMods: "text,image,file", discount: true},
	{key: "minimax-m4", name: "MiniMax M4", routerID: "minimax-m4", credits: "60", estPerWeek: "15,000", input: "0.8", output: "3.1", cache: "0.05", context: "1000000", reasoning: "0", inputMods: "text"},
	{key: "minimax-m3-1-flash", name: "MiniMax M3.1 Flash", routerID: "minimax-m3.1-flash", credits: "60", estPerWeek: "16,300", input: "0.1425", output: "0.57", cache: "0.01425", listInput: "0.15", listOutput: "0.6", listCache: "0.015", context: "1000000", reasoning: "1", inputMods: "text,image,video", discount: true},
	{key: "glm-5-3-flash", name: "GLM-5.3 Flash", routerID: "glm-5.3-flash", credits: "60", estPerWeek: "18,000", input: "0.075", output: "0.25", cache: "0.015", context: "1048000", reasoning: "1", inputMods: "text,image,video"},
	{key: "hy4-1-flash", name: "Hunyuan Hy4.1 Flash", routerID: "hy4.1-flash", routerName: "Hunyuan Hy4.1 Flash", credits: "60", estPerWeek: "97,000", input: "0.035", output: "0.1405", cache: "0.0015", context: "1048576", reasoning: "0", inputMods: "text,image"},
	{key: "deepseek-v4-flash-vision-exp", name: "DeepSeek V4 Flash Vision Exp", routerID: "deepseek-v4-flash-vision-exp", credits: "60", estPerWeek: "19,000", input: "0.176", output: "0.528", cache: "0.0056", listInput: "0.44", listOutput: "1.32", listCache: "0.014", context: "1048576", reasoning: "1", inputMods: "text,image", discount: true},
	{key: "mimo-v2-6-flash", name: "MiMo V2.6 Flash", routerID: "mimo-v2.6-flash", credits: "15", estPerWeek: "20,675", input: "0.14", output: "0.28", cache: "0.0028", context: "1048576", reasoning: "1", inputMods: "text,image,audio,video"},
	{key: "deepseek-v4-flash", name: "DeepSeek V4 Flash", routerID: "deepseek-v4-flash", credits: "60", estPerWeek: "36,700", input: "0.176", output: "0.528", cache: "0.0056", listInput: "0.44", listOutput: "1.32", listCache: "0.014", context: "1048576", reasoning: "1", inputMods: "text", discount: true},
	{key: "kimi-k3-2-flash", name: "Kimi K3.2 Flash", routerID: "kimi-k3.2-flash", credits: "100", estPerWeek: "121,333", input: "0.3", output: "1.2", cache: "0.006", context: "1048000", reasoning: "1", inputMods: "text"},
	{key: "kimi-k3-2-flash-eco", name: "Kimi K3.2 Flash Eco", credits: "140", estPerWeek: "173,333"},
	{key: "deepseek-v4-1-flash", name: "DeepSeek V4.1 Flash 1214", routerID: "deepseek-v4.1-flash-1214", credits: "140", estPerWeek: "173,333", input: "0.06", output: "0.24", cache: "0.0012", listInput: "0.3", listOutput: "1.2", listCache: "0.006", context: "1048576", reasoning: "1", inputMods: "text,image", discount: true},
	{key: "deepseek-v4-1-flash-eco", name: "DeepSeek V4.1 Flash Eco", routerID: "deepseek-v4.1-flash-eco", credits: "220", estPerWeek: "266,933", input: "0.105", output: "0.42", cache: "0.0021", listInput: "0.3", listOutput: "1.2", listCache: "0.006", context: "1048576", reasoning: "1", inputMods: "text,image", discount: true},
}

func openDesignUsageHTML(ecoYearEnd bool) string {
	var b strings.Builder
	b.WriteString(`<html><body><section class="design-plan-usage" data-design-plan-usage data-tier="go" data-usage-axis="regular" data-eco-all-tiers>`)
	b.WriteString(`<div class="dpu-row dpu-head" role="row"><span>Model</span><span>Est. requests / 7 days</span><span>Monthly usage</span></div>`)
	for _, r := range odFixtureRows {
		if r.key == "deepseek-v4-1-flash-eco" {
			continue
		}
		fmt.Fprintf(&b, `<div class="dpu-row" role="row" data-usage-model="%s:regular"><span class="dpu-model" role="cell"><strong>%s</strong></span><span class="dpu-number" role="cell"><span data-usage-value="go">%s</span></span><span class="dpu-number" role="cell"><span data-usage-value="go">$%s</span></span></div>`, r.key, r.name, r.estPerWeek, r.credits)
	}
	if ecoYearEnd {
		b.WriteString(`<div class="dpu-row" role="row" data-eco-usage-row data-year-end-coding-model="deepseek-v4-1-flash-eco:regular"><span class="dpu-model"><strong>DeepSeek V4.1 Flash Eco</strong></span><span class="dpu-number"><span data-usage-value="go">266,933</span></span><span class="dpu-number"><span data-usage-value="go">$220</span></span></div>`)
	} else {
		b.WriteString(`<div class="dpu-row" role="row" data-eco-usage-row><span class="dpu-model"><strong>DeepSeek V4.1 Flash Eco</strong></span><span class="dpu-number"><span data-usage-value="go">266,933</span></span><span class="dpu-number"><span data-usage-value="go">$220</span></span></div>`)
	}
	b.WriteString(`<div class="dpu-row" role="row" data-usage-model="deepseek-v4-1-flash:valley" data-deepseek-valley-row hidden><span class="dpu-model"><strong>DeepSeek V4.1 Flash 1214</strong></span><span class="dpu-number"><span data-usage-value="go">346,666</span></span><span class="dpu-number"><span data-usage-value="go">$71.43 / week</span></span></div>`)
	b.WriteString(`<div class="dpu-row dpu-axis" aria-hidden="true"><span>100</span></div></section></body></html>`)
	return b.String()
}

func openDesignModelsHTML(useTable bool) string {
	var b strings.Builder
	b.WriteString(`<html><body>`)
	for _, r := range odFixtureRows {
		if r.routerID == "" {
			continue
		}
		routerName := r.name
		if r.routerName != "" {
			routerName = r.routerName
		}
		listInput, listOutput, listCache := r.listPrices()
		if useTable {
			fmt.Fprintf(&b, `<table><tr data-model-tr data-id="%s" data-name="%s" data-type="llm" data-input-mods="%s" data-input="%s" data-cache-price="%s" data-context="%s" data-reasoning="%s">`, r.routerID, routerName, r.inputMods, r.input, r.cache, r.context, r.reasoning)
			if r.discount {
				fmt.Fprintf(&b, `<td class="mono-val">ctx</td><td class="mono-val"><span class="price-stack"><s class="price-orig">$%s / $%s</s><span class="price-eff">$%s / $%s</span></span></td><td class="mono-val"><span class="price-stack"><s class="price-orig">$%s</s><span class="price-eff">$%s</span></span></td></tr>`, listInput, listOutput, r.input, r.output, listCache, r.cache)
			} else {
				fmt.Fprintf(&b, `<td class="mono-val">ctx</td><td class="mono-val"><span class="price-stack"><span class="price-plain">$%s / $%s</span></span></td><td class="mono-val"><span class="price-stack"><span class="price-plain">$%s</span></span></td></tr>`, r.input, r.output, r.cache)
			}
			continue
		}
		fmt.Fprintf(&b, `<article class="model-row" data-model-row data-id="%s" data-name="%s" data-type="llm" data-input-mods="%s" data-input="%s" data-cache-price="%s" data-context="%s" data-reasoning="%s">`, r.routerID, routerName, r.inputMods, r.input, r.cache, r.context, r.reasoning)
		b.WriteString(`<div class="model-row-meta">`)
		if r.discount {
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$%s</s><span class="price-eff">$%s/M</span> in</span>`, listInput, r.input)
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$%s</s><span class="price-eff">$%s/M</span> out</span>`, listOutput, r.output)
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$%s</s><span class="price-eff">$%s/M</span> cache</span>`, listCache, r.cache)
		} else {
			fmt.Fprintf(&b, `<span class="mono-val"><span class="price-plain">$%s/M</span> in</span>`, r.input)
			fmt.Fprintf(&b, `<span class="mono-val"><span class="price-plain">$%s/M</span> out</span>`, r.output)
			fmt.Fprintf(&b, `<span class="mono-val"><span class="price-plain">$%s/M</span> cache</span>`, r.cache)
		}
		b.WriteString(`</div></article>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func buildViaSource(usageHTML, modelsHTML string, fetchedAt time.Time) (models.ProviderSyncData, error) {
	src := opendesign.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenDesignPricingURL: []byte(usageHTML),
		crawl.OpenDesignModelsURL:  []byte(modelsHTML),
	}})
	return src.Build(context.Background(), fetchedAt)
}

func TestBuildOpenDesignProviderData(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	data, err := buildViaSource(openDesignUsageHTML(false), openDesignModelsHTML(false), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if data.Provider.ID != "opendesign" || data.Provider.Name != "OpenDesign" {
		t.Fatalf("provider = %+v, want opendesign/OpenDesign", data.Provider)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "od-go" {
		t.Fatalf("plans = %+v, want [od-go]", data.Plans)
	}
	plan := data.Plans[0]
	if plan.Name != "OpenDesign Go" || plan.MonthlyPriceUSD != 10 || plan.MonthlyCreditUSD != 220 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 220 {
		t.Fatalf("plan pricing/limits = %+v", plan)
	}
	if plan.Limit5hUSD == nil || *plan.Limit5hUSD != 18 || plan.LimitWeeklyUSD == nil || *plan.LimitWeeklyUSD != 55 {
		t.Fatalf("plan dollar limits = %+v", plan)
	}
	if plan.Limit5hPercent == nil || *plan.Limit5hPercent != 8.18 || plan.LimitWeeklyPercent == nil || *plan.LimitWeeklyPercent != 25 || plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("plan percents = %+v", plan)
	}

	wantOrder := []string{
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
	if len(data.Models) != len(wantOrder) {
		t.Fatalf("models = %d, want %d: %+v", len(data.Models), len(wantOrder), data.Models)
	}
	byID := map[string]models.AIModel{}
	for i, m := range data.Models {
		if m.ID != wantOrder[i] {
			t.Fatalf("model[%d] = %q, want %q", i, m.ID, wantOrder[i])
		}
		byID[m.ID] = m
	}
	if byID["deepseek-v4.1-flash-1214"].Slug != "deepseek-v4-1-flash-1214" ||
		byID["kimi-k3.2-flash"].Slug != "kimi-k3-2-flash" ||
		byID["kimi-k3.2-flash-eco"].Slug != "kimi-k3-2-flash-eco" {
		t.Fatalf("unexpected slugs: %+v / %+v / %+v", byID["deepseek-v4.1-flash-1214"], byID["kimi-k3.2-flash"], byID["kimi-k3.2-flash-eco"])
	}
	if !byID["deepseek-v4-pro"].SupportsText || byID["deepseek-v4-pro"].SupportsVision || !byID["deepseek-v4-pro"].SupportsReasoning {
		t.Fatalf("unexpected deepseek-v4-pro capabilities: %+v", byID["deepseek-v4-pro"])
	}
	if !byID["deepseek-v4.1-flash-1214"].SupportsVision || !byID["deepseek-v4.1-flash-1214"].SupportsReasoning {
		t.Fatalf("unexpected deepseek-v4.1-flash-1214 capabilities: %+v", byID["deepseek-v4.1-flash-1214"])
	}
	if !byID["hy4.1-flash"].SupportsVision || byID["hy4.1-flash"].SupportsReasoning {
		t.Fatalf("unexpected hy4.1-flash capabilities: %+v", byID["hy4.1-flash"])
	}
	if byID["minimax-m4"].SupportsVision || byID["minimax-m4"].SupportsReasoning {
		t.Fatalf("unexpected minimax-m4 capabilities: %+v", byID["minimax-m4"])
	}
	if byID["minimax-m4"].ContextWindow == nil || *byID["minimax-m4"].ContextWindow != 1000000 {
		t.Fatalf("minimax-m4 context = %v", byID["minimax-m4"].ContextWindow)
	}
	if byID["kimi-k2.7-code"].Name != "Kimi K2.7 Code" || byID["kimi-k2.7-code"].ContextWindow == nil || *byID["kimi-k2.7-code"].ContextWindow != 262000 {
		t.Fatalf("kimi-k2.7-code metadata = %+v", byID["kimi-k2.7-code"])
	}
	kimiEco := byID["kimi-k3.2-flash-eco"]
	if kimiEco.Name != "Kimi K3.2 Flash Eco" || kimiEco.SupportsText != true || kimiEco.SupportsVision != byID["kimi-k3.2-flash"].SupportsVision || kimiEco.SupportsReasoning != byID["kimi-k3.2-flash"].SupportsReasoning || kimiEco.ContextWindow == nil || *kimiEco.ContextWindow != *byID["kimi-k3.2-flash"].ContextWindow {
		t.Fatalf("unexpected kimi eco fallback metadata: %+v", kimiEco)
	}
	if byID["deepseek-v4-pro"].OutputLimit != nil || byID["deepseek-v4-pro"].IntelligenceIndex != nil || byID["deepseek-v4-pro"].ReleaseDate != nil {
		t.Fatalf("expected nil enriched fields: %+v", byID["deepseek-v4-pro"])
	}

	if len(data.Pricing) != len(wantOrder) {
		t.Fatalf("pricing rows = %d, want %d", len(data.Pricing), len(wantOrder))
	}
	pricingByID := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		if p.ProviderID != "opendesign" || p.Tier != models.TierStandard || p.CacheWrite != nil {
			t.Fatalf("unexpected pricing metadata: %+v", p)
		}
		pricingByID[p.ModelID] = p
	}
	for _, id := range wantOrder {
		if _, ok := pricingByID[id]; !ok {
			t.Fatalf("missing pricing for %q", id)
		}
	}
	priceChecks := map[string][3]float64{ // input, output, cache (Router list prices)
		"deepseek-v4-pro":              {1.32, 3.96, 0.044},
		"deepseek-v4.1-flash-1214":     {0.3, 1.2, 0.006},
		"deepseek-v4.1-flash-economy":  {0.3, 1.2, 0.006},
		"kimi-k3.2-flash":              {0.3, 1.2, 0.006},
		"kimi-k3.2-flash-eco":          {0.3, 1.2, 0.006},
		"glm-5.3-flash":                {0.075, 0.25, 0.015},
		"hy4.1-flash":                  {0.035, 0.1405, 0.0015},
		"kimi-k2.7-code":               {0.95, 4, 0.19},
		"hy4-flash":                    {0.07, 0.281, 0.003},
		"hy4-preview":                  {0.834, 2.501, 0.042},
		"claude-haiku-5-5":             {0.1, 0.5, 0.01},
		"mimo-v2.6-pro":                {0.435, 0.87, 0.0036},
		"gpt-6-luna":                   {0.1, 0.5, 0.01},
		"minimax-m4":                   {0.8, 3.1, 0.05},
		"minimax-m3.1-flash":           {0.15, 0.6, 0.015},
		"deepseek-v4-flash-vision-exp": {0.44, 1.32, 0.014},
		"mimo-v2.6-flash":              {0.14, 0.28, 0.0028},
		"deepseek-v4-flash":            {0.44, 1.32, 0.014},
	}
	for id, want := range priceChecks {
		p, ok := pricingByID[id]
		if !ok {
			t.Fatalf("missing pricing for %q", id)
		}
		if !approxEqual(p.Input, want[0]) || !approxEqual(p.Output, want[1]) || !approxEqual(p.CacheRead, want[2]) {
			t.Fatalf("%s pricing = %+v, want %v", id, p, want)
		}
	}

	wantCredits := map[string]float64{
		"deepseek-v4-pro":              60,
		"kimi-k2.7-code":               60,
		"hy4-flash":                    60,
		"hy4-preview":                  60,
		"claude-haiku-5-5":             15,
		"mimo-v2.6-pro":                15,
		"gpt-6-luna":                   15,
		"minimax-m4":                   60,
		"minimax-m3.1-flash":           60,
		"glm-5.3-flash":                60,
		"hy4.1-flash":                  60,
		"deepseek-v4-flash-vision-exp": 60,
		"mimo-v2.6-flash":              15,
		"deepseek-v4-flash":            60,
		"kimi-k3.2-flash":              100,
		"kimi-k3.2-flash-eco":          140,
		"deepseek-v4.1-flash-1214":     140,
		"deepseek-v4.1-flash-economy":  220,
	}
	wantWeekly := map[string]float64{
		"deepseek-v4-pro":              3120,
		"kimi-k2.7-code":               3750,
		"hy4-flash":                    48500,
		"hy4-preview":                  3920,
		"claude-haiku-5-5":             5400,
		"mimo-v2.6-pro":                6650,
		"gpt-6-luna":                   12100,
		"minimax-m4":                   15000,
		"minimax-m3.1-flash":           16300,
		"glm-5.3-flash":                18000,
		"hy4.1-flash":                  97000,
		"deepseek-v4-flash-vision-exp": 19000,
		"mimo-v2.6-flash":              20675,
		"deepseek-v4-flash":            36700,
		"kimi-k3.2-flash":              121333,
		"kimi-k3.2-flash-eco":          173333,
		"deepseek-v4.1-flash-1214":     173333,
		"deepseek-v4.1-flash-economy":  266933,
	}
	if len(data.PlanModels) != len(wantCredits) {
		t.Fatalf("plan models = %d, want %d", len(data.PlanModels), len(wantCredits))
	}
	for _, pm := range data.PlanModels {
		if pm.PlanID != "od-go" {
			t.Fatalf("estimate plan = %q, want od-go", pm.PlanID)
		}
		want, ok := wantCredits[pm.ModelID]
		if !ok || !approxEqual(pm.MonthlyCreditsUSD, want) {
			t.Fatalf("%s credits = %v, want %v", pm.ModelID, pm.MonthlyCreditsUSD, want)
		}
		week, ok := wantWeekly[pm.ModelID]
		if !ok {
			t.Fatalf("unexpected od-go plan model %q", pm.ModelID)
		}
		if pm.EstPerWeek == nil || !approxEqual(*pm.EstPerWeek, week) {
			t.Fatalf("%s est_per_week = %v, want %v", pm.ModelID, pm.EstPerWeek, week)
		}
		if pm.EstPerMonth == nil || !approxEqual(*pm.EstPerMonth, week*4) {
			t.Fatalf("%s est_per_month = %v, want %v", pm.ModelID, pm.EstPerMonth, week*4)
		}
		if pm.EstPer5h != nil || pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
			t.Fatalf("%s must only publish weekly/monthly native estimates: %+v", pm.ModelID, pm)
		}
		if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenDesignPricingURL {
			t.Fatalf("%s source_url = %v, want %s", pm.ModelID, pm.SourceURL, crawl.OpenDesignPricingURL)
		}
		if pm.FetchedAt == nil || !pm.FetchedAt.Equal(now) {
			t.Fatalf("%s fetched_at = %v, want %v", pm.ModelID, pm.FetchedAt, now)
		}
	}
}

func TestBuildOpenDesignProviderDataUsesOwnRouterRowForKimiEco(t *testing.T) {
	modelsHTML := openDesignModelsHTML(false)
	custom := `<article class="model-row" data-model-row data-id="kimi-k3.2-flash-eco" data-name="Kimi K3.2 Flash Eco Router" data-type="llm" data-input-mods="text,image" data-input="0.31" data-cache-price="0.007" data-context="200000" data-reasoning="0"><div class="model-row-meta"><span class="mono-val"><span class="price-plain">$0.31/M</span> in</span><span class="mono-val"><span class="price-plain">$1.3/M</span> out</span><span class="mono-val"><span class="price-plain">$0.007/M</span> cache</span></div></article>`
	modelsHTML = strings.Replace(modelsHTML, `</body>`, custom+`</body>`, 1)
	if !strings.Contains(modelsHTML, "Kimi K3.2 Flash Eco Router") {
		t.Fatal("test fixture: custom router row was not inserted")
	}
	data, err := buildViaSource(openDesignUsageHTML(false), modelsHTML, time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var eco *models.AIModel
	for i := range data.Models {
		if data.Models[i].ID == "kimi-k3.2-flash-eco" {
			eco = &data.Models[i]
		}
	}
	if eco == nil || eco.Name != "Kimi K3.2 Flash Eco Router" || !eco.SupportsVision || eco.SupportsReasoning || eco.ContextWindow == nil || *eco.ContextWindow != 200000 {
		t.Fatalf("unexpected kimi eco router override metadata: %+v", eco)
	}
	var pricing *models.ModelPricing
	for i := range data.Pricing {
		if data.Pricing[i].ModelID == "kimi-k3.2-flash-eco" {
			pricing = &data.Pricing[i]
		}
	}
	if pricing == nil || !approxEqual(pricing.Input, 0.31) || !approxEqual(pricing.Output, 1.3) || !approxEqual(pricing.CacheRead, 0.007) {
		t.Fatalf("unexpected kimi eco router override pricing: %+v", pricing)
	}
	var estimate *models.PlanModelEstimate
	for i := range data.PlanModels {
		if data.PlanModels[i].ModelID == "kimi-k3.2-flash-eco" {
			estimate = &data.PlanModels[i]
		}
	}
	if estimate == nil || estimate.MonthlyCreditsUSD != 140 || estimate.EstPerWeek == nil || *estimate.EstPerWeek != 173333 || estimate.EstPerMonth == nil || *estimate.EstPerMonth != 693332 {
		t.Fatalf("unexpected kimi eco usage estimate: %+v", estimate)
	}
}

func TestBuildOpenDesignProviderDataReportsUnmappedUsageKey(t *testing.T) {
	usage := openDesignUsageHTML(false)
	extra := `<div class="dpu-row" role="row" data-usage-model="brand-new-od:regular"><span class="dpu-model"><strong>Brand New OD</strong></span><span class="dpu-number"><span data-usage-value="go">1,000</span></span><span class="dpu-number"><span data-usage-value="go">$10</span></span></div>`
	usage = strings.Replace(usage, `<div class="dpu-row dpu-head"`, extra+`<div class="dpu-row dpu-head"`, 1)
	if !strings.Contains(usage, "brand-new-od") {
		t.Fatal("test fixture: extra usage row was not inserted")
	}
	data, err := buildViaSource(usage, openDesignModelsHTML(false), time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := models.ModelMapGap{Provider: "opendesign", RawID: "brand-new-od"}
	if len(data.MappingGaps) != 1 || data.MappingGaps[0] != want {
		t.Fatalf("MappingGaps = %+v, want %+v", data.MappingGaps, want)
	}
	if len(data.Models) != 18 {
		t.Fatalf("models = %d, want 18 known Go models", len(data.Models))
	}
}

func TestBuildOpenDesignProviderDataIgnoresUnrelatedRouterModels(t *testing.T) {
	modelsHTML := openDesignModelsHTML(false)
	modelsHTML = strings.Replace(modelsHTML, `</body>`,
		`<article class="model-row" data-id="unrelated-router-model" data-name="Unrelated Router Model" data-type="llm" data-input-mods="text" data-input="0.5" data-cache-price="0.05" data-context="1000000" data-reasoning="1"><div class="model-row-meta"><span class="mono-val"><span class="price-plain">$0.5/M</span> in</span><span class="mono-val"><span class="price-plain">$1/M</span> out</span><span class="mono-val"><span class="price-plain">$0.05/M</span> cache</span></div></article></body>`, 1)
	data, err := buildViaSource(openDesignUsageHTML(false), modelsHTML, time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.MappingGaps) != 0 {
		t.Fatalf("MappingGaps = %+v, want none for router models outside the Go plan", data.MappingGaps)
	}
}

func TestOpenDesignSourceFetchSemantics(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	src := opendesign.New(testutil.FakeFetcher{})
	if src.ID() != "opendesign" || src.Authoritative() {
		t.Fatalf("source metadata: id=%q authoritative=%v", src.ID(), src.Authoritative())
	}

	failing := opendesign.New(testutil.FakeFetcher{Errs: map[string]error{crawl.OpenDesignPricingURL: errors.New("down")}})
	if _, err := failing.Build(context.Background(), now); err == nil {
		t.Fatal("expected error when fetch fails")
	}

	if _, err := buildViaSource("", "", now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty html err = %v, want ErrEmptyCrawlResult", err)
	}

	// Pricing-page style Eco row carries data-year-end-coding-model instead of data-usage-model.
	if _, err := buildViaSource(openDesignUsageHTML(true), openDesignModelsHTML(false), now); err != nil {
		t.Fatalf("eco year-end variant Build: %v", err)
	}

	// Table fallback layout still parses.
	if _, err := buildViaSource(openDesignUsageHTML(false), openDesignModelsHTML(true), now); err != nil {
		t.Fatalf("table layout Build: %v", err)
	}

	usage := openDesignUsageHTML(false)
	modelsHTML := openDesignModelsHTML(false)

	// Router pages render both article and table rows for the same model; the
	// second layout tag is ignored rather than treated as a duplicate.
	secondLayout := `<table><tr data-model-tr data-id="hy4-flash" data-name="Hunyuan Hy4 Flash" data-type="llm" data-input-mods="text,image" data-input="0.0665" data-cache-price="0.00285" data-context="1048576" data-reasoning="1"><td>ctx</td><td><span class="price-stack"><span class="price-eff">$0.0665 / $0.26695</span></span></td><td><span class="price-stack"><span class="price-eff">$0.00285</span></span></td></tr></table>`
	dualLayout := strings.Replace(modelsHTML, `</body>`, secondLayout+`</body>`, 1)
	if dualLayout == modelsHTML {
		t.Fatal("test fixture: second layout row was not inserted")
	}
	if _, err := buildViaSource(usage, dualLayout, now); err != nil {
		t.Fatalf("dual layout Build: %v", err)
	}

	missingRow := strings.Replace(usage, `<div class="dpu-row" role="row" data-usage-model="hy4-flash:regular"><span class="dpu-model" role="cell"><strong>Hunyuan 4 Flash</strong></span><span class="dpu-number" role="cell"><span data-usage-value="go">48,500</span></span><span class="dpu-number" role="cell"><span data-usage-value="go">$60</span></span></div>`, "", 1)
	if missingRow == usage {
		t.Fatal("test fixture: missing usage row was not removed")
	}
	if _, err := buildViaSource(missingRow, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing usage row err = %v, want ErrEmptyCrawlResult", err)
	}

	duplicateRow := strings.Replace(usage, `<div class="dpu-row dpu-head"`, `<div class="dpu-row" role="row" data-usage-model="deepseek-v4-pro:regular"><span class="dpu-model"><strong>DeepSeek V4 Pro</strong></span><span data-usage-value="go">1</span><span data-usage-value="go">$60</span></div><div class="dpu-row dpu-head"`, 1)
	if duplicateRow == usage {
		t.Fatal("test fixture: duplicate usage row was not inserted")
	}
	if _, err := buildViaSource(duplicateRow, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("duplicate usage row err = %v, want ErrEmptyCrawlResult", err)
	}

	badCredit := strings.Replace(usage, `<span data-usage-value="go">$60</span>`, `<span data-usage-value="go">$0</span>`, 1)
	if badCredit == usage {
		t.Fatal("test fixture: bad credit was not inserted")
	}
	if _, err := buildViaSource(badCredit, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("zero credit err = %v, want ErrEmptyCrawlResult", err)
	}

	zeroEstimate := strings.Replace(usage, `<span data-usage-value="go">3,120</span>`, `<span data-usage-value="go">0</span>`, 1)
	if zeroEstimate == usage {
		t.Fatal("test fixture: zero estimate was not inserted")
	}
	if _, err := buildViaSource(zeroEstimate, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("zero estimate err = %v, want ErrEmptyCrawlResult", err)
	}

	malformedEstimate := strings.Replace(usage, `<span data-usage-value="go">3,120</span>`, `<span data-usage-value="go">n/a</span>`, 1)
	if malformedEstimate == usage {
		t.Fatal("test fixture: malformed estimate was not inserted")
	}
	if _, err := buildViaSource(malformedEstimate, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed estimate err = %v, want ErrEmptyCrawlResult", err)
	}

	missingEstimate := strings.Replace(usage, `<span data-usage-value="go">3,120</span>`, `<span data-usage-value="go"></span>`, 1)
	if missingEstimate == usage {
		t.Fatal("test fixture: missing estimate was not inserted")
	}
	if _, err := buildViaSource(missingEstimate, modelsHTML, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing estimate err = %v, want ErrEmptyCrawlResult", err)
	}

	missingModel := strings.Replace(modelsHTML, `data-id="hy4-flash"`, `data-id="removed-model"`, 1)
	if missingModel == modelsHTML {
		t.Fatal("test fixture: model id was not changed")
	}
	if _, err := buildViaSource(usage, missingModel, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing router model err = %v, want ErrEmptyCrawlResult", err)
	}

	missingKimiParent := strings.Replace(modelsHTML, `data-id="kimi-k3.2-flash"`, `data-id="removed-kimi"`, 1)
	if missingKimiParent == modelsHTML {
		t.Fatal("test fixture: kimi parent id was not changed")
	}
	if _, err := buildViaSource(usage, missingKimiParent, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing kimi fallback parent err = %v, want ErrEmptyCrawlResult", err)
	}

	duplicateRouter := strings.Replace(modelsHTML, `</body>`, `<article class="model-row" data-id="deepseek-v4-pro" data-name="DeepSeek V4 Pro" data-type="llm" data-input-mods="text" data-input="0.264" data-cache-price="0.0088" data-context="1048000" data-reasoning="1"><div class="model-row-meta"><span class="mono-val"><span class="price-plain">$0.264/M</span> in</span><span class="mono-val"><span class="price-plain">$0.792/M</span> out</span><span class="mono-val"><span class="price-plain">$0.0088/M</span> cache</span></div></article></body>`, 1)
	if duplicateRouter == modelsHTML {
		t.Fatal("test fixture: duplicate router row was not inserted")
	}
	if _, err := buildViaSource(usage, duplicateRouter, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("duplicate router row err = %v, want ErrEmptyCrawlResult", err)
	}

	zeroOutput := strings.Replace(modelsHTML, `<s class="price-orig">$3.96</s>`, `<s class="price-orig">$0</s>`, 1)
	if zeroOutput == modelsHTML {
		t.Fatal("test fixture: zero output was not inserted")
	}
	if _, err := buildViaSource(usage, zeroOutput, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("zero output price err = %v, want ErrEmptyCrawlResult", err)
	}

	malformedInput := strings.Replace(modelsHTML, `<s class="price-orig">$1.32</s>`, `<s class="price-orig">$oops</s>`, 1)
	if malformedInput == modelsHTML {
		t.Fatal("test fixture: malformed input was not inserted")
	}
	if _, err := buildViaSource(usage, malformedInput, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed input price err = %v, want ErrEmptyCrawlResult", err)
	}
}

func TestBuildOpenDesignProviderDataUsesListPricesInBothLayouts(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for _, useTable := range []bool{false, true} {
		data, err := buildViaSource(openDesignUsageHTML(false), openDesignModelsHTML(useTable), now)
		if err != nil {
			t.Fatalf("useTable=%v Build: %v", useTable, err)
		}
		pricingByID := map[string]models.ModelPricing{}
		for _, p := range data.Pricing {
			pricingByID[p.ModelID] = p
		}
		checks := map[string][3]float64{
			"deepseek-v4.1-flash-1214":    {0.3, 1.2, 0.006},
			"deepseek-v4.1-flash-economy": {0.3, 1.2, 0.006},
			"deepseek-v4-pro":             {1.32, 3.96, 0.044},
			"deepseek-v4-flash":           {0.44, 1.32, 0.014},
			"hy4-flash":                   {0.07, 0.281, 0.003},
		}
		for id, want := range checks {
			p := pricingByID[id]
			if !approxEqual(p.Input, want[0]) || !approxEqual(p.Output, want[1]) || !approxEqual(p.CacheRead, want[2]) {
				t.Fatalf("useTable=%v %s pricing = %+v, want list %v", useTable, id, p, want)
			}
		}
	}
}
