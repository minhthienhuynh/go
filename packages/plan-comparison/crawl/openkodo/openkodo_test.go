package openkodo_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/openkodo"
	"plancomparison/internal/testutil"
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
		{"code":"tencent/hy4.1-flash","name":"Hunyuan 4.1 Flash","kind":"chat","is_active":true,"provider":"tencent","context_window":1048000,"max_output":65536,"capabilities":["text","reasoning","vision"],"input_price_micros_per_mtok":70000,"output_price_micros_per_mtok":280000,"cached_input_price_micros_per_mtok":3000},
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
			"tencent/hy4.1-flash":15000000,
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
	data, err := buildViaSource([]byte(openKodoModelsFixture()), []byte(openKodoPlansFixture()), now)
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
		"deepseek-v4.1-flash-1017": true,
		"deepseek-v4-pro":          true,
		"glm-5.3":                  true,
		"glm-5.3-flash":            true,
		"hy4":                      true,
		"hy4-flash":                true,
		"hy4.1-flash":              true,
		"subq-savant-1.4":          true,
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
	if !byID["deepseek-v4.1-flash-1017"].SupportsVision || !byID["deepseek-v4.1-flash-1017"].SupportsReasoning {
		t.Fatalf("deepseek-v4.1-flash capabilities not detected: %+v", byID["deepseek-v4.1-flash-1017"])
	}

	if len(data.Pricing) != 10 {
		t.Fatalf("pricing rows = %d, want 10 (8 standard + 2 DeepSeek peak)", len(data.Pricing))
	}
	pricingByKey := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		pricingByKey[p.ModelID+":"+string(p.Tier)] = p
	}
	dsStd := pricingByKey["deepseek-v4.1-flash-1017:standard"]
	if !approxEqual(dsStd.Input, 0.15) || !approxEqual(dsStd.Output, 0.6) || !approxEqual(dsStd.CacheRead, 0.003) {
		t.Fatalf("deepseek flash standard pricing = %+v, want offpeak 0.15/0.6/0.003", dsStd)
	}
	dsPeak, ok := pricingByKey["deepseek-v4.1-flash-1017:peak"]
	if !ok {
		t.Fatalf("missing deepseek-v4.1-flash peak pricing row")
	}
	if !approxEqual(dsPeak.Input, 0.3) || !approxEqual(dsPeak.Output, 1.2) || !approxEqual(dsPeak.CacheRead, 0.006) {
		t.Fatalf("deepseek flash peak pricing = %+v, want base 0.3/1.2/0.006", dsPeak)
	}
	wantWindows := []models.PricingWindow{
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
	}
	if dsPeak.PeakWindows == nil || !reflect.DeepEqual(dsPeak.PeakWindows.V, wantWindows) {
		t.Fatalf("deepseek peak windows = %+v", dsPeak.PeakWindows)
	}
	if dsPeak.PeakSchedule == nil || *dsPeak.PeakSchedule != "Mon–Fri 01:00–04:00 & 06:00–10:00 UTC; CN holidays off-peak" {
		t.Fatalf("deepseek peak schedule = %v", dsPeak.PeakSchedule)
	}
	glmStd := pricingByKey["glm-5.3:standard"]
	if !approxEqual(glmStd.Input, 1.4) || !approxEqual(glmStd.Output, 4.4) || !approxEqual(glmStd.CacheRead, 0.26) {
		t.Fatalf("glm-5.3 standard pricing = %+v, want 1.4/4.4/0.26", glmStd)
	}
	if _, ok := pricingByKey["glm-5.3:peak"]; ok {
		t.Fatalf("glm-5.3 must not have a peak pricing row")
	}

	wantEst := map[string][3]float64{ // month, 5h, week
		"deepseek-v4.1-flash-1017": {19000, 4800, 9600},
		"deepseek-v4-pro":          {2600, 1000, 2000},
		"glm-5.3":                  {630, 250, 500},
		"glm-5.3-flash":            {5600, 2200, 4400},
		"hy4":                      {1800, 740, 1400},
		"hy4-flash":                {36000, 9000, 18000},
		"hy4.1-flash":              {13000, 9000, 13000},
		"subq-savant-1.4":          {18000, 4600, 9300},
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
		if pm.ModelID == "deepseek-v4.1-flash-1017" || pm.ModelID == "hy4-flash" || pm.ModelID == "subq-savant-1.4" {
			wantCredit = 40
		} else if pm.ModelID == "hy4.1-flash" {
			wantCredit = 15
		}
		if !approxEqual(pm.MonthlyCreditsUSD, wantCredit) {
			t.Fatalf("%s MonthlyCreditsUSD = %v, want %v", pm.ModelID, pm.MonthlyCreditsUSD, wantCredit)
		}
	}
}

func TestBuildOpenKodoProviderDataEmptyAndInvalid(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	emptyPlans := `{"plans":[{"code":"lite","included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],"model_allowances":{"lite":{}}}`
	if _, err := buildViaSource([]byte(openKodoModelsFixture()), []byte(emptyPlans), now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty allowances err = %v, want ErrEmptyCrawlResult", err)
	}

	if _, err := buildViaSource([]byte(openKodoModelsFixture()), []byte(`{not json`), now); err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed plans err = %v, want decode error", err)
	}

	if _, err := buildViaSource([]byte(`{not json`), []byte(openKodoPlansFixture()), now); err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed models err = %v, want decode error", err)
	}
}

type fakeFetcher struct {
	bodies map[string][]byte
	errs   map[string]error
}

func (f fakeFetcher) Get(_ context.Context, url string) ([]byte, error) {
	if err := f.errs[url]; err != nil {
		return nil, err
	}
	return f.bodies[url], nil
}

func buildViaSource(modelsJSON []byte, plansJSON []byte, fetchedAt time.Time) (models.ProviderSyncData, error) {
	src := openkodo.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenKodoModelsURL: modelsJSON,
		crawl.OpenKodoPlansURL:  plansJSON,
	}})
	return src.Build(context.Background(), fetchedAt)
}

func TestOpenKodoSourceFetchSemantics(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	src := openkodo.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenKodoModelsURL: []byte(openKodoModelsFixture()),
		crawl.OpenKodoPlansURL:  []byte(openKodoPlansFixture()),
	}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build unexpected error: %v", err)
	}
	if len(data.Models) != 8 {
		t.Fatalf("models = %d, want 8", len(data.Models))
	}

	failing := openkodo.New(testutil.FakeFetcher{Errs: map[string]error{crawl.OpenKodoPlansURL: errors.New("plans down")}})
	if _, err := failing.Build(context.Background(), now); err == nil {
		t.Fatal("expected error when OpenKodo plans fetch fails")
	}
}
