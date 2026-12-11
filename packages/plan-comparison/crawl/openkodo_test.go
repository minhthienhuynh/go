package crawl_test

import (
	"errors"
	"math"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"

	"plancomparison/crawl"
	"plancomparison/models"
)

func openKodoModelsFixture() string {
	return `{"models":[
		{"code":"deepseek-v4.1-flash-1017","name":"DeepSeek V4.1 Flash 1017","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning","vision","tools","json","streaming"],"input_price_micros_per_mtok":300000,"output_price_micros_per_mtok":1200000,"cached_input_price_micros_per_mtok":6000,"offpeak_input_price_micros_per_mtok":150000,"offpeak_output_price_micros_per_mtok":600000,"offpeak_cached_input_price_micros_per_mtok":3000},
		{"code":"glm-5.3","name":"GLM-5.3","kind":"chat","is_active":true,"provider":"glm","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","tools","vision"],"input_price_micros_per_mtok":1400000,"output_price_micros_per_mtok":4400000,"cached_input_price_micros_per_mtok":260000},
		{"code":"hy4-flash","name":"Hunyuan 4 Flash","kind":"chat","is_active":true,"provider":"tencent","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","tools"],"input_price_micros_per_mtok":70000,"output_price_micros_per_mtok":281000,"cached_input_price_micros_per_mtok":3000},
		{"code":"subq-savant-1.4","name":"SubQ Savant 1.4","kind":"chat","is_active":true,"provider":"subq","context_window":4194304,"max_output":4194304,"capabilities":["text","reasoning","vision"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000},
		{"code":"deepseek-v4-pro-0813","name":"DeepSeek V4 Pro 0813","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":1320000,"output_price_micros_per_mtok":3960000,"cached_input_price_micros_per_mtok":44000,"offpeak_input_price_micros_per_mtok":660000,"offpeak_output_price_micros_per_mtok":1980000,"offpeak_cached_input_price_micros_per_mtok":22000},
		{"code":"glm-5.3-flash","name":"GLM-5.3 Flash","kind":"chat","is_active":true,"provider":"glm","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","tools"],"input_price_micros_per_mtok":150000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":30000},
		{"code":"hy4","name":"Hunyuan 4","kind":"chat","is_active":true,"provider":"tencent","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning","tools"],"input_price_micros_per_mtok":834000,"output_price_micros_per_mtok":2501000,"cached_input_price_micros_per_mtok":42000},
		{"code":"deepseek-v4.1-flash-economy","name":"DeepSeek V4.1 Flash Eco","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning","vision"],"input_price_micros_per_mtok":300000,"output_price_micros_per_mtok":1200000,"cached_input_price_micros_per_mtok":6000,"offpeak_input_price_micros_per_mtok":150000,"offpeak_output_price_micros_per_mtok":600000,"offpeak_cached_input_price_micros_per_mtok":3000},
		{"code":"kling-3.0","name":"Kling 3.0","kind":"video","is_active":true,"provider":"kling","context_window":0,"max_output":0,"capabilities":[]}
	]}`
}

func openKodoPlansFixture() string {
	return `{
		"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],
		"model_allowances":{"lite":{
			"deepseek-v4.1-flash-1017":40000000,
			"glm-5.3":25000000,
			"hy4-flash":40000000,
			"subq-savant-1.4":40000000,
			"deepseek-v4-pro-0813":25000000,
			"glm-5.3-flash":25000000,
			"hy4":25000000,
			"kling-3.0":40000000
		}}
	}`
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestBuildOpenKodoProviderDataLiteModelsAndEstimates(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	data, err := crawl.BuildOpenKodoProviderData(crawl.OpenKodoBuildInput{
		ModelsJSON: []byte(openKodoModelsFixture()),
		PlansJSON:  []byte(openKodoPlansFixture()),
		FetchedAt:  now,
	})
	if err != nil {
		t.Fatalf("BuildOpenKodoProviderData: %v", err)
	}

	if data.Provider.ID != "openkodo" {
		t.Fatalf("provider ID = %q, want openkodo", data.Provider.ID)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "ok-lite" {
		t.Fatalf("plans = %+v, want [ok-lite]", data.Plans)
	}

	wantModels := map[string]bool{
		"deepseek-v4.1-flash": true,
		"deepseek-v4-pro":     true,
		"glm-5.3":             true,
		"glm-5.3-flash":       true,
		"hy4":                 true,
		"hy4-flash":           true,
		"subq-savant-1.4":     true,
	}
	if len(data.Models) != len(wantModels) {
		t.Fatalf("models = %d, want %d: %+v", len(data.Models), len(wantModels), data.Models)
	}
	byID := map[string]models.AIModel{}
	for _, m := range data.Models {
		if !wantModels[m.ID] {
			t.Fatalf("unexpected model %q (eco/kling must be skipped, aliases applied)", m.ID)
		}
		byID[m.ID] = m
	}
	if !byID["deepseek-v4.1-flash"].SupportsVision || !byID["deepseek-v4.1-flash"].SupportsReasoning {
		t.Fatalf("deepseek-v4.1-flash capabilities not detected: %+v", byID["deepseek-v4.1-flash"])
	}

	if len(data.Pricing) != 9 {
		t.Fatalf("pricing rows = %d, want 9 (7 standard + 2 DeepSeek peak)", len(data.Pricing))
	}
	pricingByKey := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		pricingByKey[p.ModelID+":"+p.Tier] = p
	}
	dsStd := pricingByKey["deepseek-v4.1-flash:standard"]
	if !approxEqual(dsStd.Input, 0.15) || !approxEqual(dsStd.Output, 0.6) || !approxEqual(dsStd.CacheRead, 0.003) {
		t.Fatalf("deepseek flash standard pricing = %+v, want offpeak 0.15/0.6/0.003", dsStd)
	}
	dsPeak, ok := pricingByKey["deepseek-v4.1-flash:peak"]
	if !ok {
		t.Fatalf("missing deepseek-v4.1-flash peak pricing row")
	}
	if !approxEqual(dsPeak.Input, 0.3) || !approxEqual(dsPeak.Output, 1.2) || !approxEqual(dsPeak.CacheRead, 0.006) {
		t.Fatalf("deepseek flash peak pricing = %+v, want base 0.3/1.2/0.006", dsPeak)
	}
	if dsPeak.PeakSchedule != nil {
		t.Fatalf("peak schedule = %v, want nil", dsPeak.PeakSchedule)
	}
	glmStd := pricingByKey["glm-5.3:standard"]
	if !approxEqual(glmStd.Input, 1.4) || !approxEqual(glmStd.Output, 4.4) || !approxEqual(glmStd.CacheRead, 0.26) {
		t.Fatalf("glm-5.3 standard pricing = %+v, want 1.4/4.4/0.26", glmStd)
	}
	if _, ok := pricingByKey["glm-5.3:peak"]; ok {
		t.Fatalf("glm-5.3 must not have a peak pricing row")
	}

	wantEst := map[string][3]float64{ // month, 5h, week
		"deepseek-v4.1-flash": {19000, 4800, 9600},
		"deepseek-v4-pro":     {2600, 1000, 2000},
		"glm-5.3":             {630, 250, 500},
		"glm-5.3-flash":       {5600, 2200, 4400},
		"hy4":                 {1800, 740, 1400},
		"hy4-flash":           {36000, 9000, 18000},
		"subq-savant-1.4":     {18000, 4600, 9300},
	}
	if len(data.PlanModels) != len(wantEst) {
		t.Fatalf("estimates = %d, want %d", len(data.PlanModels), len(wantEst))
	}
	for _, pm := range data.PlanModels {
		want, ok := wantEst[pm.ModelID]
		if !ok {
			t.Fatalf("unexpected estimate for model %q", pm.ModelID)
		}
		if pm.PlanID != "ok-lite" {
			t.Fatalf("estimate plan = %q, want ok-lite", pm.PlanID)
		}
		if pm.EstPerMonth == nil || *pm.EstPerMonth != want[0] {
			t.Fatalf("%s EstPerMonth = %v, want %v", pm.ModelID, pm.EstPerMonth, want[0])
		}
		if pm.EstPer5h == nil || *pm.EstPer5h != want[1] {
			t.Fatalf("%s EstPer5h = %v, want %v", pm.ModelID, pm.EstPer5h, want[1])
		}
		if pm.EstPerWeek == nil || *pm.EstPerWeek != want[2] {
			t.Fatalf("%s EstPerWeek = %v, want %v", pm.ModelID, pm.EstPerWeek, want[2])
		}
		wantCredit := 25.0
		if pm.ModelID == "deepseek-v4.1-flash" || pm.ModelID == "hy4-flash" || pm.ModelID == "subq-savant-1.4" {
			wantCredit = 40
		}
		if !approxEqual(pm.MonthlyCreditsUSD, wantCredit) {
			t.Fatalf("%s MonthlyCreditsUSD = %v, want %v", pm.ModelID, pm.MonthlyCreditsUSD, wantCredit)
		}
	}
}

func TestBuildOpenKodoProviderDataEmptyAndInvalid(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	emptyPlans := `{"plans":[{"code":"lite","included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],"model_allowances":{"lite":{}}}`
	if _, err := crawl.BuildOpenKodoProviderData(crawl.OpenKodoBuildInput{
		ModelsJSON: []byte(openKodoModelsFixture()),
		PlansJSON:  []byte(emptyPlans),
		FetchedAt:  now,
	}); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty allowances err = %v, want ErrEmptyCrawlResult", err)
	}

	if _, err := crawl.BuildOpenKodoProviderData(crawl.OpenKodoBuildInput{
		ModelsJSON: []byte(openKodoModelsFixture()),
		PlansJSON:  []byte(`{not json`),
		FetchedAt:  now,
	}); err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed plans err = %v, want decode error", err)
	}

	if _, err := crawl.BuildOpenKodoProviderData(crawl.OpenKodoBuildInput{
		ModelsJSON: []byte(`{not json`),
		PlansJSON:  []byte(openKodoPlansFixture()),
		FetchedAt:  now,
	}); err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed models err = %v, want decode error", err)
	}
}

func TestFetchOpenKodo(t *testing.T) {
	t.Run("returns both bodies on success", func(t *testing.T) {
		client, ctx := newFetchTestClient(t)
		httpclienttest.New(client).
			Respond("openkodo.ai/api/public/models", httpclienttest.Text(`{"models":[]}`)).
			Respond("openkodo.ai/api/public/plans", httpclienttest.Text(`{"plans":[]}`))

		modelsJSON, plansJSON, err := crawl.FetchOpenKodo(ctx)
		if err != nil {
			t.Fatalf("FetchOpenKodo unexpected error: %v", err)
		}
		if string(modelsJSON) != `{"models":[]}` {
			t.Fatalf("modelsJSON = %q", modelsJSON)
		}
		if string(plansJSON) != `{"plans":[]}` {
			t.Fatalf("plansJSON = %q", plansJSON)
		}
	})

	t.Run("returns error when plans URL returns 500", func(t *testing.T) {
		client, ctx := newFetchTestClient(t)
		fake := httpclienttest.New(client).
			Respond("openkodo.ai/api/public/models", httpclienttest.Text(`{"models":[]}`)).
			Respond("openkodo.ai/api/public/plans", httpclienttest.Status(http.StatusInternalServerError))

		if _, _, err := crawl.FetchOpenKodo(ctx); err == nil {
			t.Fatal("expected error when OpenKodo plans fetch fails")
		}
		if got := countSent(fake, crawl.OpenKodoPlansURL); got != 2 {
			t.Fatalf("OpenKodoPlansURL attempts = %d, want 2", got)
		}
	})
}
