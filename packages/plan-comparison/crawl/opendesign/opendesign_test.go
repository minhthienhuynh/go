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
	key       string
	name      string
	routerID  string
	credits   string
	input     string
	output    string
	cache     string
	context   string
	reasoning string
	inputMods string
	discount  bool
}

var odFixtureRows = []odFixtureRow{
	{"deepseek-v4-pro", "DeepSeek V4 Pro", "deepseek-v4-pro", "60", "0.264", "0.792", "0.0088", "1048000", "1", "text", true},
	{"kimi-k2-7-code", "Kimi K2.7 Code", "kimi-k2.7-code", "60", "0.9025", "3.8", "0.1805", "262000", "1", "text,image", true},
	{"hy4-flash", "Hunyuan 4 Flash", "hy4-flash", "60", "0.0665", "0.26695", "0.00285", "1048576", "1", "text,image", true},
	{"hy4-preview", "Hy4 Preview", "hy4-preview", "60", "0.7923", "2.37595", "0.0399", "1048576", "1", "text", true},
	{"claude-haiku-5-5", "Claude Haiku 5.5", "claude-haiku-5.5", "15", "0.095", "0.475", "0.0095", "1000000", "1", "text,image,file", true},
	{"mimo-v2-6-pro", "MiMo V2.6 Pro", "mimo-v2.6-pro", "15", "0.435", "0.87", "0.0036", "1048576", "1", "text,image,audio,video", false},
	{"gpt-6-luna", "GPT-6 Luna", "gpt-6-luna", "15", "0.095", "0.475", "0.0095", "1050000", "1", "text,image,file", true},
	{"minimax-m4", "MiniMax M4", "minimax-m4", "60", "0.8", "3.1", "0.05", "1000000", "0", "text", false},
	{"minimax-m3-1-flash", "MiniMax M3.1 Flash", "minimax-m3.1-flash", "60", "0.1425", "0.57", "0.01425", "1000000", "1", "text,image,video", true},
	{"glm-5-3-flash", "GLM-5.3 Flash", "glm-5.3-flash", "60", "0.075", "0.25", "0.015", "1048000", "1", "text,image,video", false},
	{"hy4-1-flash", "hy4.1-flash", "hy4.1-flash", "60", "0.035", "0.1405", "0.0015", "1048576", "0", "text,image", false},
	{"deepseek-v4-flash-vision-exp", "DeepSeek V4 Flash Vision Exp", "deepseek-v4-flash-vision-exp", "60", "0.176", "0.528", "0.0056", "1048576", "1", "text,image", true},
	{"mimo-v2-6-flash", "MiMo V2.6 Flash", "mimo-v2.6-flash", "15", "0.14", "0.28", "0.0028", "1048576", "1", "text,image,audio,video", false},
	{"deepseek-v4-flash", "DeepSeek V4 Flash", "deepseek-v4-flash", "60", "0.176", "0.528", "0.0056", "1048576", "1", "text", true},
	{"kimi-k3-2-flash", "Kimi K3.2 Flash", "kimi-k3.2-flash", "80", "0.3", "1.2", "0.006", "1048000", "1", "text", false},
	{"deepseek-v4-1-flash", "DeepSeek V4.1 Flash 1214", "deepseek-v4.1-flash-1214", "140", "0.06", "0.24", "0.0012", "1048576", "1", "text,image", true},
	{"deepseek-v4-1-flash-eco", "DeepSeek V4.1 Flash Eco", "deepseek-v4.1-flash-economy", "220", "0.105", "0.42", "0.0021", "1048576", "1", "text,image", true},
}

func openDesignUsageHTML(ecoYearEnd bool) string {
	var b strings.Builder
	b.WriteString(`<html><body><section class="design-plan-usage" data-design-plan-usage data-tier="go" data-usage-axis="regular" data-eco-all-tiers>`)
	b.WriteString(`<div class="dpu-row dpu-head" role="row"><span>Model</span><span>Est. requests / 7 days</span><span>Monthly usage</span></div>`)
	for _, r := range odFixtureRows {
		if r.key == "deepseek-v4-1-flash-eco" {
			continue
		}
		fmt.Fprintf(&b, `<div class="dpu-row" role="row" data-usage-model="%s:regular"><span class="dpu-model" role="cell"><strong>%s</strong></span><span class="dpu-number" role="cell"><span data-usage-value="go">1,234</span></span><span class="dpu-number" role="cell"><span data-usage-value="go">$%s</span></span></div>`, r.key, r.name, r.credits)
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
		if useTable {
			fmt.Fprintf(&b, `<table><tr data-model-tr data-id="%s" data-name="%s" data-type="llm" data-input-mods="%s" data-input="%s" data-cache-price="%s" data-context="%s" data-reasoning="%s">`, r.routerID, r.name, r.inputMods, r.input, r.cache, r.context, r.reasoning)
			if r.discount {
				fmt.Fprintf(&b, `<td class="mono-val">ctx</td><td class="mono-val"><span class="price-stack"><s class="price-orig">$9 / $9</s><span class="price-eff">$%s / $%s</span></span></td><td class="mono-val"><span class="price-stack"><span class="price-eff">$%s</span></span></td></tr>`, r.input, r.output, r.cache)
			} else {
				fmt.Fprintf(&b, `<td class="mono-val">ctx</td><td class="mono-val"><span class="price-stack"><span class="price-plain">$%s / $%s</span></span></td><td class="mono-val"><span class="price-stack"><span class="price-plain">$%s</span></span></td></tr>`, r.input, r.output, r.cache)
			}
			continue
		}
		fmt.Fprintf(&b, `<article class="model-row" data-model-row data-id="%s" data-name="%s" data-type="llm" data-input-mods="%s" data-input="%s" data-cache-price="%s" data-context="%s" data-reasoning="%s">`, r.routerID, r.name, r.inputMods, r.input, r.cache, r.context, r.reasoning)
		b.WriteString(`<div class="model-row-meta">`)
		if r.discount {
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$9</s><span class="price-eff">$%s/M</span> in</span>`, r.input)
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$9</s><span class="price-eff">$%s/M</span> out</span>`, r.output)
			fmt.Fprintf(&b, `<span class="mono-val"><s class="price-orig">$9</s><span class="price-eff">$%s/M</span> cache</span>`, r.cache)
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
		crawl.OpenDesignGoURL:     []byte(usageHTML),
		crawl.OpenDesignModelsURL: []byte(modelsHTML),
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
	if byID["deepseek-v4.1-flash-1214"].Slug != "deepseek-v4-1-flash-1214" || byID["kimi-k3.2-flash"].Slug != "kimi-k3-2-flash" {
		t.Fatalf("unexpected slugs: %+v / %+v", byID["deepseek-v4.1-flash-1214"], byID["kimi-k3.2-flash"])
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
	priceChecks := map[string][3]float64{ // input, output, cache
		"deepseek-v4-pro":              {0.264, 0.792, 0.0088},
		"deepseek-v4.1-flash-1214":     {0.06, 0.24, 0.0012},
		"deepseek-v4.1-flash-economy":  {0.105, 0.42, 0.0021},
		"kimi-k3.2-flash":              {0.3, 1.2, 0.006},
		"glm-5.3-flash":                {0.075, 0.25, 0.015},
		"hy4.1-flash":                  {0.035, 0.1405, 0.0015},
		"kimi-k2.7-code":               {0.9025, 3.8, 0.1805},
		"hy4-flash":                    {0.0665, 0.26695, 0.00285},
		"hy4-preview":                  {0.7923, 2.37595, 0.0399},
		"claude-haiku-5-5":             {0.095, 0.475, 0.0095},
		"mimo-v2.6-pro":                {0.435, 0.87, 0.0036},
		"gpt-6-luna":                   {0.095, 0.475, 0.0095},
		"minimax-m4":                   {0.8, 3.1, 0.05},
		"minimax-m3.1-flash":           {0.1425, 0.57, 0.01425},
		"deepseek-v4-flash-vision-exp": {0.176, 0.528, 0.0056},
		"mimo-v2.6-flash":              {0.14, 0.28, 0.0028},
		"deepseek-v4-flash":            {0.176, 0.528, 0.0056},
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
		"kimi-k3.2-flash":              80,
		"deepseek-v4.1-flash-1214":     140,
		"deepseek-v4.1-flash-economy":  220,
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
		if pm.EstPerMonth != nil || pm.EstPer5h != nil || pm.EstPerWeek != nil || pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
			t.Fatalf("%s must have nil native request estimates: %+v", pm.ModelID, pm)
		}
		if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenDesignGoURL {
			t.Fatalf("%s source_url = %v, want %s", pm.ModelID, pm.SourceURL, crawl.OpenDesignGoURL)
		}
		if pm.FetchedAt == nil || !pm.FetchedAt.Equal(now) {
			t.Fatalf("%s fetched_at = %v, want %v", pm.ModelID, pm.FetchedAt, now)
		}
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
	if len(data.Models) != 17 {
		t.Fatalf("models = %d, want 17 known Go models", len(data.Models))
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

	failing := opendesign.New(testutil.FakeFetcher{Errs: map[string]error{crawl.OpenDesignGoURL: errors.New("down")}})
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

	missingRow := strings.Replace(usage, `<div class="dpu-row" role="row" data-usage-model="hy4-flash:regular"><span class="dpu-model" role="cell"><strong>Hunyuan 4 Flash</strong></span><span class="dpu-number" role="cell"><span data-usage-value="go">1,234</span></span><span class="dpu-number" role="cell"><span data-usage-value="go">$60</span></span></div>`, "", 1)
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

	missingModel := strings.Replace(modelsHTML, `data-id="hy4-flash"`, `data-id="removed-model"`, 1)
	if missingModel == modelsHTML {
		t.Fatal("test fixture: model id was not changed")
	}
	if _, err := buildViaSource(usage, missingModel, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing router model err = %v, want ErrEmptyCrawlResult", err)
	}

	zeroOutput := strings.Replace(modelsHTML, `<span class="price-eff">$0.792/M</span> out`, `<span class="price-eff">$0/M</span> out`, 1)
	if zeroOutput == modelsHTML {
		t.Fatal("test fixture: zero output was not inserted")
	}
	if _, err := buildViaSource(usage, zeroOutput, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("zero output price err = %v, want ErrEmptyCrawlResult", err)
	}
}
