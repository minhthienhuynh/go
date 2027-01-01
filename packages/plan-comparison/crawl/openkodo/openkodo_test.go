package openkodo_test

import (
	"context"
	"encoding/json"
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
		{"code":"muse-ember-1.1","name":"Muse Ember 1.1","kind":"chat","is_active":true,"provider":"muse","context_window":1048576,"max_output":524288,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":56000,"output_price_micros_per_mtok":280000,"cached_input_price_micros_per_mtok":1600},
		{"code":"subq-savant-1.4","name":"SubQ Savant 1.4","kind":"chat","is_active":true,"provider":"subq","context_window":4194304,"max_output":4194304,"capabilities":["text","reasoning","vision"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000},
		{"code":"deepseek-v4.1-flash-1017","name":"DeepSeek V4.1 Flash 1017","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":393216,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":300000,"output_price_micros_per_mtok":1200000,"cached_input_price_micros_per_mtok":6000,"offpeak_input_price_micros_per_mtok":150000,"offpeak_output_price_micros_per_mtok":600000,"offpeak_cached_input_price_micros_per_mtok":3000},
		{"code":"deepseek-v4.1-flash-1214","name":"DeepSeek V4.1 Flash 1214","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":393216,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":300000,"output_price_micros_per_mtok":1200000,"cached_input_price_micros_per_mtok":6000,"offpeak_input_price_micros_per_mtok":150000,"offpeak_output_price_micros_per_mtok":600000,"offpeak_cached_input_price_micros_per_mtok":3000},
		{"code":"deepseek-v4.1-flash-economy","name":"DeepSeek V4.1 Flash Eco","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":393216,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":300000,"output_price_micros_per_mtok":1200000,"cached_input_price_micros_per_mtok":6000,"offpeak_input_price_micros_per_mtok":150000,"offpeak_output_price_micros_per_mtok":600000,"offpeak_cached_input_price_micros_per_mtok":3000},
		{"code":"claude-haiku-5-5","name":"Claude Haiku 5.5","kind":"chat","is_active":true,"provider":"anthropic","context_window":1000000,"max_output":64000,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000,"cache_write_price_micros_per_mtok":125000},
		{"code":"deepseek-v4.1-flash-economy-1214","name":"DeepSeek V4.1 Flash Economy 1214","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":393216,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":240000,"output_price_micros_per_mtok":960000,"cached_input_price_micros_per_mtok":5000,"offpeak_input_price_micros_per_mtok":120000,"offpeak_output_price_micros_per_mtok":480000,"offpeak_cached_input_price_micros_per_mtok":2000},
		{"code":"deepseek-v4-pro-0813","name":"DeepSeek V4 Pro 0813","kind":"chat","is_active":true,"provider":"deepseek","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","tools"],"input_price_micros_per_mtok":1320000,"output_price_micros_per_mtok":3960000,"cached_input_price_micros_per_mtok":44000,"offpeak_input_price_micros_per_mtok":660000,"offpeak_output_price_micros_per_mtok":1980000,"offpeak_cached_input_price_micros_per_mtok":22000},
		{"code":"glm-5.3","name":"GLM-5.3","kind":"chat","is_active":true,"provider":"glm","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":1400000,"output_price_micros_per_mtok":4400000,"cached_input_price_micros_per_mtok":260000},
		{"code":"kling-3.0","name":"Kling 3.0","kind":"video","is_active":true,"provider":"kling","context_window":0,"max_output":0,"capabilities":[]},
		{"code":"MiniMax-M4","name":"MiniMax M4","kind":"chat","is_active":true,"provider":"minimax","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":800000,"output_price_micros_per_mtok":3100000,"cached_input_price_micros_per_mtok":50000},
		{"code":"glm-5.3-flash","name":"GLM-5.3 Flash","kind":"chat","is_active":true,"provider":"glm","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":150000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":30000},
		{"code":"hy4-flash","name":"Hunyuan 4 Flash","kind":"chat","is_active":true,"provider":"tencent","context_window":1000000,"max_output":131072,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":70000,"output_price_micros_per_mtok":281000,"cached_input_price_micros_per_mtok":3000},
		{"code":"hy4","name":"Hunyuan 4","kind":"chat","is_active":true,"provider":"tencent","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning","tools"],"input_price_micros_per_mtok":834000,"output_price_micros_per_mtok":2501000,"cached_input_price_micros_per_mtok":42000},
		{"code":"broken-unallowed","name":"Broken Unallowed","kind":"chat","is_active":true,"provider":"broken","context_window":0,"max_output":0,"capabilities":["text"],"input_price_micros_per_mtok":0,"output_price_micros_per_mtok":0,"cached_input_price_micros_per_mtok":0},
		{"code":"tencent/hy4.1-flash","name":"Hunyuan 4.1 Flash","kind":"chat","is_active":true,"provider":"tencent","context_window":1000000,"max_output":64000,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":70000,"output_price_micros_per_mtok":280000,"cached_input_price_micros_per_mtok":3000},
		{"code":"gpt-6-luna","name":"GPT 6 Luna","kind":"chat","is_active":true,"provider":"openai","context_window":1050000,"max_output":128000,"capabilities":["text","reasoning","vision","tools"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000,"cache_write_price_micros_per_mtok":125000}
	]}`
}

func openKodoPlansFixture() string {
	return `{
		"plans":[
			{"code":"lite","price_cents":490,"included_credits_micros":40000000,"credits_per_5h_micros":4000000,"credits_per_week_micros":10000000},
			{"code":"pro","price_cents":1990,"included_credits_micros":250000000,"credits_per_5h_micros":37500000,"credits_per_week_micros":75000000}
		],
		"model_allowances":{
			"lite":{
				"deepseek-v4.1-flash-1017":60000000,
				"deepseek-v4.1-flash-1214":60000000,
				"deepseek-v4-pro-0813":5000000,
				"glm-5.3":35000000,
				"glm-5.3-flash":45000000,
				"hy4-flash":5000000,
				"hy4":5000000,
				"tencent/hy4.1-flash":5000000
			},
			"go":{
				"muse-ember-1.1":20000000,
				"deepseek-v4.1-flash-1017":120000000,
				"deepseek-v4.1-flash-1214":120000000,
				"deepseek-v4.1-flash-economy":20000000,
				"claude-haiku-5-5":25000000,
				"deepseek-v4.1-flash-economy-1214":40000000,
				"deepseek-v4-pro-0813":15000000,
				"glm-5.3":75000000,
				"MiniMax-M4":40000000,
				"glm-5.3-flash":90000000,
				"hy4-flash":10000000,
				"hy4":10000000,
				"tencent/hy4.1-flash":10000000,
				"gpt-6-luna":25000000
			},
			"pro":{"subq-savant-1.4":40000000}
		},
		"model_requests":{
			"lite":{
				"deepseek-v4.1-flash-1017":{"five_hour":1900,"monthly":19000},
				"deepseek-v4.1-flash-1214":{"five_hour":1901,"monthly":19001},
				"deepseek-v4-pro-0813":{"five_hour":410,"monthly":520},
				"glm-5.3":{"five_hour":400,"monthly":71000},
				"glm-5.3-flash":{"five_hour":890,"monthly":8900},
				"hy4-flash":{"five_hour":3600,"monthly":4501},
				"hy4":{"five_hour":290,"monthly":370},
				"tencent/hy4.1-flash":{"five_hour":3601,"monthly":4500}
			}
		}
	}`
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func floatPtr(v float64) *float64 {
	return &v
}

func TestBuildOpenKodoProviderDataLiteModelsAndEstimates(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	data, err := buildViaSource([]byte(openKodoModelsFixture()), []byte(openKodoPlansFixture()), now)
	if err != nil {
		t.Fatalf("BuildOpenKodoProviderData: %v", err)
	}

	if data.Provider.ID != "openkodo" {
		t.Fatalf("provider ID = %q, want openkodo", data.Provider.ID)
	}

	wantPlans := []models.Plan{models.DefaultOpenKodoLitePlan()}
	if len(data.Plans) != 1 || data.Plans[0].ID != "ok-lite" {
		t.Fatalf("plans = %+v, want [ok-lite]", data.Plans)
	}
	if !reflect.DeepEqual(data.Plans, wantPlans) {
		t.Fatalf("plans = %+v, want %+v", data.Plans, wantPlans)
	}

	type wantModel struct {
		id            string
		name          string
		vision        bool
		contextWindow int64
		outputLimit   int64
	}
	wantModels := []wantModel{
		{"deepseek-v4.1-flash-1017", "DeepSeek V4.1 Flash 1017", true, 1000000, 393216},
		{"deepseek-v4.1-flash-1214", "DeepSeek V4.1 Flash 1214", true, 1000000, 393216},
		{"deepseek-v4-pro", "DeepSeek V4 Pro 0813", false, 1000000, 131072},
		{"glm-5.3", "GLM-5.3", true, 1000000, 131072},
		{"glm-5.3-flash", "GLM-5.3 Flash", true, 1000000, 131072},
		{"hy4-flash", "Hunyuan 4 Flash", true, 1000000, 131072},
		{"hy4", "Hunyuan 4", false, 1000000, 65536},
		{"hy4.1-flash", "Hunyuan 4.1 Flash", true, 1000000, 64000},
	}
	if len(data.Models) != len(wantModels) {
		t.Fatalf("models = %d, want %d: %+v", len(data.Models), len(wantModels), data.Models)
	}
	for i, want := range wantModels {
		m := data.Models[i]
		if m.ID != want.id {
			t.Fatalf("models[%d].ID = %q, want %q", i, m.ID, want.id)
		}
		if m.Slug != models.SlugFromCanonicalID(m.ID) {
			t.Fatalf("%s slug = %q, want %q", m.ID, m.Slug, models.SlugFromCanonicalID(m.ID))
		}
		if m.Name != want.name {
			t.Fatalf("%s name = %q, want %q", m.ID, m.Name, want.name)
		}
		if !m.SupportsText {
			t.Fatalf("%s SupportsText = false, want true", m.ID)
		}
		if m.SupportsVision != want.vision {
			t.Fatalf("%s SupportsVision = %v, want %v", m.ID, m.SupportsVision, want.vision)
		}
		if !m.SupportsReasoning {
			t.Fatalf("%s SupportsReasoning = false, want true", m.ID)
		}
		if m.ContextWindow == nil || *m.ContextWindow != want.contextWindow {
			t.Fatalf("%s ContextWindow = %v, want %d", m.ID, m.ContextWindow, want.contextWindow)
		}
		if m.OutputLimit == nil || *m.OutputLimit != want.outputLimit {
			t.Fatalf("%s OutputLimit = %v, want %d", m.ID, m.OutputLimit, want.outputLimit)
		}
	}

	type wantPrice struct {
		input, output, cacheRead float64
		cacheWrite               *float64
	}
	wantStandard := map[string]wantPrice{
		"deepseek-v4.1-flash-1017": {0.15, 0.6, 0.003, nil},
		"deepseek-v4.1-flash-1214": {0.15, 0.6, 0.003, nil},
		"deepseek-v4-pro":          {0.66, 1.98, 0.022, nil},
		"glm-5.3":                  {1.4, 4.4, 0.26, nil},
		"glm-5.3-flash":            {0.15, 0.5, 0.03, nil},
		"hy4-flash":                {0.07, 0.281, 0.003, nil},
		"hy4":                      {0.834, 2.501, 0.042, nil},
		"hy4.1-flash":              {0.07, 0.28, 0.003, nil},
	}
	wantPeak := map[string]wantPrice{
		"deepseek-v4.1-flash-1017": {0.3, 1.2, 0.006, nil},
		"deepseek-v4.1-flash-1214": {0.3, 1.2, 0.006, nil},
		"deepseek-v4-pro":          {1.32, 3.96, 0.044, nil},
	}
	wantWindows := []models.PricingWindow{
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
	}
	const wantSchedule = "Mon–Fri 01:00–04:00 & 06:00–10:00 UTC; CN holidays off-peak"

	if len(data.Pricing) != 11 {
		t.Fatalf("pricing rows = %d, want 11 (8 standard + 3 DeepSeek peak)", len(data.Pricing))
	}
	pricingByKey := map[string]models.ModelPricing{}
	standardCount, peakCount := 0, 0
	for _, p := range data.Pricing {
		if p.ProviderID != "openkodo" {
			t.Fatalf("%s pricing provider = %q, want openkodo", p.ModelID, p.ProviderID)
		}
		key := p.ModelID + ":" + string(p.Tier)
		if _, dup := pricingByKey[key]; dup {
			t.Fatalf("duplicate pricing row %s", key)
		}
		pricingByKey[key] = p
		switch p.Tier {
		case models.TierStandard:
			standardCount++
			want, ok := wantStandard[p.ModelID]
			if !ok {
				t.Fatalf("unexpected standard pricing row for %q", p.ModelID)
			}
			if !approxEqual(p.Input, want.input) || !approxEqual(p.Output, want.output) || !approxEqual(p.CacheRead, want.cacheRead) {
				t.Fatalf("%s standard pricing = %v/%v/%v, want %v/%v/%v", p.ModelID, p.Input, p.Output, p.CacheRead, want.input, want.output, want.cacheRead)
			}
			if (p.CacheWrite == nil) != (want.cacheWrite == nil) || (p.CacheWrite != nil && !approxEqual(*p.CacheWrite, *want.cacheWrite)) {
				t.Fatalf("%s standard CacheWrite = %v, want %v", p.ModelID, p.CacheWrite, want.cacheWrite)
			}
			if p.PeakWindows != nil || p.PeakSchedule != nil {
				t.Fatalf("%s standard row must not carry peak windows/schedule", p.ModelID)
			}
		case models.TierPeak:
			peakCount++
			want, ok := wantPeak[p.ModelID]
			if !ok {
				t.Fatalf("unexpected peak pricing row for %q", p.ModelID)
			}
			if !approxEqual(p.Input, want.input) || !approxEqual(p.Output, want.output) || !approxEqual(p.CacheRead, want.cacheRead) {
				t.Fatalf("%s peak pricing = %v/%v/%v, want %v/%v/%v", p.ModelID, p.Input, p.Output, p.CacheRead, want.input, want.output, want.cacheRead)
			}
			if (p.CacheWrite == nil) != (want.cacheWrite == nil) || (p.CacheWrite != nil && !approxEqual(*p.CacheWrite, *want.cacheWrite)) {
				t.Fatalf("%s peak CacheWrite = %v, want %v", p.ModelID, p.CacheWrite, want.cacheWrite)
			}
			if p.PeakWindows == nil || !reflect.DeepEqual(p.PeakWindows.V, wantWindows) {
				t.Fatalf("%s peak windows = %+v, want %+v", p.ModelID, p.PeakWindows, wantWindows)
			}
			if p.PeakSchedule == nil || *p.PeakSchedule != wantSchedule {
				t.Fatalf("%s peak schedule = %v, want %q", p.ModelID, p.PeakSchedule, wantSchedule)
			}
		default:
			t.Fatalf("%s unexpected pricing tier %q", p.ModelID, p.Tier)
		}
	}
	if standardCount != len(wantStandard) {
		t.Fatalf("standard rows = %d, want %d", standardCount, len(wantStandard))
	}
	if peakCount != len(wantPeak) {
		t.Fatalf("peak rows = %d, want %d", peakCount, len(wantPeak))
	}
	for id := range wantStandard {
		if _, ok := pricingByKey[id+":"+string(models.TierStandard)]; !ok {
			t.Fatalf("missing standard pricing row for %q", id)
		}
	}
	for id := range wantPeak {
		if _, ok := pricingByKey[id+":"+string(models.TierPeak)]; !ok {
			t.Fatalf("missing peak pricing row for %q", id)
		}
	}

	type wantEstimate struct {
		credits, month, h5 float64
	}
	wantEstimates := map[string]wantEstimate{
		"ok-lite|deepseek-v4.1-flash-1017": {60, 19000, 1900},
		"ok-lite|deepseek-v4.1-flash-1214": {60, 19001, 1901},
		"ok-lite|deepseek-v4-pro":          {5, 520, 410},
		"ok-lite|glm-5.3":                  {35, 71000, 400},
		"ok-lite|glm-5.3-flash":            {45, 8900, 890},
		"ok-lite|hy4-flash":                {5, 4501, 3600},
		"ok-lite|hy4":                      {5, 370, 290},
		"ok-lite|hy4.1-flash":              {5, 4500, 3601},
	}
	if len(data.PlanModels) != 8 {
		t.Fatalf("estimates = %d, want 8 (Lite only)", len(data.PlanModels))
	}
	liteCount := 0
	estimatesByKey := map[string]models.PlanModelEstimate{}
	for _, pm := range data.PlanModels {
		switch pm.PlanID {
		case "ok-lite":
			liteCount++
		default:
			t.Fatalf("unexpected estimate plan %q", pm.PlanID)
		}
		key := pm.PlanID + "|" + pm.ModelID
		if _, dup := estimatesByKey[key]; dup {
			t.Fatalf("duplicate estimate %s", key)
		}
		estimatesByKey[key] = pm
		want, ok := wantEstimates[key]
		if !ok {
			t.Fatalf("unexpected estimate %s", key)
		}
		if !approxEqual(pm.MonthlyCreditsUSD, want.credits) {
			t.Fatalf("%s MonthlyCreditsUSD = %v, want %v", key, pm.MonthlyCreditsUSD, want.credits)
		}
		if pm.EstPerMonth == nil || !approxEqual(*pm.EstPerMonth, want.month) {
			t.Fatalf("%s EstPerMonth = %v, want %v", key, pm.EstPerMonth, want.month)
		}
		if pm.EstPer5h == nil || !approxEqual(*pm.EstPer5h, want.h5) {
			t.Fatalf("%s EstPer5h = %v, want %v", key, pm.EstPer5h, want.h5)
		}
		if pm.EstPerWeek != nil {
			t.Fatalf("%s EstPerWeek = %v, want nil (OpenKodo publishes no weekly request estimate)", key, *pm.EstPerWeek)
		}
		if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenKodoPricingURL {
			t.Fatalf("%s SourceURL = %v, want %q", key, pm.SourceURL, crawl.OpenKodoPricingURL)
		}
		if pm.FetchedAt == nil || pm.FetchedAt.Location() != time.UTC || !pm.FetchedAt.Equal(now) {
			t.Fatalf("%s FetchedAt = %v, want UTC %v", key, pm.FetchedAt, now)
		}
		if pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
			t.Fatalf("%s native boost/base fields must be nil: boost=%v base=%v", key, pm.BoostMultiple, pm.BaseEstPerMonth)
		}
	}
	if liteCount != 8 {
		t.Fatalf("Lite estimates = %d, want 8", liteCount)
	}
	for key := range wantEstimates {
		if _, ok := estimatesByKey[key]; !ok {
			t.Fatalf("missing estimate %s", key)
		}
	}

	zone := time.FixedZone("UTC+8", 8*60*60)
	localNow := time.Date(2026, 12, 25, 20, 0, 0, 0, zone)
	localData, err := buildViaSource([]byte(openKodoModelsFixture()), []byte(openKodoPlansFixture()), localNow)
	if err != nil {
		t.Fatalf("BuildOpenKodoProviderData non-UTC now: %v", err)
	}
	if len(localData.PlanModels) != 8 {
		t.Fatalf("non-UTC estimates = %d, want 8", len(localData.PlanModels))
	}
	for _, pm := range localData.PlanModels {
		if pm.FetchedAt == nil {
			t.Fatalf("%s:%s FetchedAt = nil", pm.PlanID, pm.ModelID)
		}
		if pm.FetchedAt.Location() != time.UTC {
			t.Fatalf("%s:%s FetchedAt location = %v, want UTC", pm.PlanID, pm.ModelID, pm.FetchedAt.Location())
		}
		if !pm.FetchedAt.Equal(localNow) {
			t.Fatalf("%s:%s FetchedAt = %v, want %v", pm.PlanID, pm.ModelID, pm.FetchedAt, localNow)
		}
	}
}

func TestBuildOpenKodoProviderDataIgnoresBrokenGoData(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	root := decodeFixture(t, openKodoPlansFixture())
	plans := root["plans"].([]any)
	goPlan := map[string]any{
		"code": "go", "price_cents": 0, "included_credits_micros": 0,
		"credits_per_5h_micros": 0, "credits_per_week_micros": 0,
	}
	root["plans"] = append(append([]any{}, goPlan), append(plans, cloneFixtureMap(goPlan))...)
	allow := mustAllowanceMap(t, root, "go")
	allow["glm-5.3"] = -5
	allow["mystery-go-only-model"] = 40000000

	data, err := buildViaSource([]byte(openKodoModelsFixture()), encodeFixture(t, root), now)
	if err != nil {
		t.Fatalf("expected broken/absent go data to be ignored, got err %v", err)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "ok-lite" {
		t.Fatalf("plans = %+v, want only ok-lite", data.Plans)
	}
	for _, pm := range data.PlanModels {
		if pm.PlanID != "ok-lite" {
			t.Fatalf("unexpected non-lite estimate: %+v", pm)
		}
	}
}

func TestBuildOpenKodoProviderDataPlanAndRequestFieldsComeFromAPI(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	root := decodeFixture(t, openKodoPlansFixture())
	litePlanEntry := mustPlanEntry(t, root, "lite")
	litePlanEntry["price_cents"] = 525
	litePlanEntry["credits_per_5h_micros"] = 5000000
	litePlanEntry["credits_per_week_micros"] = 12000000
	mr := mustModelRequestMap(t, root, "lite")
	mr["deepseek-v4.1-flash-1214"] = map[string]any{"five_hour": 2222, "monthly": 34567}

	data, err := buildViaSource([]byte(openKodoModelsFixture()), encodeFixture(t, root), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.Plans) != 1 {
		t.Fatalf("plans = %+v, want 1", data.Plans)
	}
	pl := data.Plans[0]
	if !approxEqual(pl.MonthlyPriceUSD, 5.25) || !approxEqual(pl.MonthlyCreditUSD, 40) || !approxEqual(pl.LimitMonthlyUSD, 40) {
		t.Fatalf("plan monthly fields = %+v, want price 5.25 pool 40", pl)
	}
	if pl.Limit5hUSD == nil || !approxEqual(*pl.Limit5hUSD, 5) || pl.Limit5hPercent == nil || !approxEqual(*pl.Limit5hPercent, 12.5) {
		t.Fatalf("plan 5h fields = usd %v pct %v, want 5 / 12.5%%", pl.Limit5hUSD, pl.Limit5hPercent)
	}
	if pl.LimitWeeklyUSD == nil || !approxEqual(*pl.LimitWeeklyUSD, 12) || pl.LimitWeeklyPercent == nil || !approxEqual(*pl.LimitWeeklyPercent, 30) {
		t.Fatalf("plan weekly fields = usd %v pct %v, want 12 / 30%%", pl.LimitWeeklyUSD, pl.LimitWeeklyPercent)
	}
	for _, pm := range data.PlanModels {
		if pm.ModelID != "deepseek-v4.1-flash-1214" {
			continue
		}
		if pm.EstPer5h == nil || !approxEqual(*pm.EstPer5h, 2222) || pm.EstPerMonth == nil || !approxEqual(*pm.EstPerMonth, 34567) {
			t.Fatalf("estimate did not use model_requests values: %+v", pm)
		}
	}
}

func mustModelRequestMap(t *testing.T, root map[string]any, planCode string) map[string]any {
	t.Helper()
	all, ok := root["model_requests"].(map[string]any)
	if !ok {
		t.Fatalf("model_requests missing")
	}
	mr, ok := all[planCode].(map[string]any)
	if !ok {
		t.Fatalf("model_requests[%q] missing", planCode)
	}
	return mr
}

func decodeFixture(t *testing.T, raw string) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return root
}

func encodeFixture(t *testing.T, root map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	return b
}

func cloneFixtureMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func mustModelEntry(t *testing.T, root map[string]any, code string) map[string]any {
	t.Helper()
	for _, item := range root["models"].([]any) {
		m := item.(map[string]any)
		if m["code"] == code {
			return m
		}
	}
	t.Fatalf("model %q not in fixture", code)
	return nil
}

func removeModelEntry(t *testing.T, root map[string]any, code string) {
	t.Helper()
	items := root["models"].([]any)
	out := make([]any, 0, len(items))
	found := false
	for _, item := range items {
		m := item.(map[string]any)
		if m["code"] == code {
			found = true
			continue
		}
		out = append(out, item)
	}
	if !found {
		t.Fatalf("model %q not in fixture", code)
	}
	root["models"] = out
}

func duplicateModelEntry(t *testing.T, root map[string]any, code string) {
	t.Helper()
	dup := cloneFixtureMap(mustModelEntry(t, root, code))
	root["models"] = append(root["models"].([]any), dup)
}

func mustPlanEntry(t *testing.T, root map[string]any, code string) map[string]any {
	t.Helper()
	for _, item := range root["plans"].([]any) {
		p := item.(map[string]any)
		if p["code"] == code {
			return p
		}
	}
	t.Fatalf("plan %q not in fixture", code)
	return nil
}

func removePlanEntry(t *testing.T, root map[string]any, code string) {
	t.Helper()
	items := root["plans"].([]any)
	out := make([]any, 0, len(items))
	found := false
	for _, item := range items {
		p := item.(map[string]any)
		if p["code"] == code {
			found = true
			continue
		}
		out = append(out, item)
	}
	if !found {
		t.Fatalf("plan %q not in fixture", code)
	}
	root["plans"] = out
}

func duplicatePlanEntry(t *testing.T, root map[string]any, code string) {
	t.Helper()
	dup := cloneFixtureMap(mustPlanEntry(t, root, code))
	root["plans"] = append(root["plans"].([]any), dup)
}

func mustAllowanceMap(t *testing.T, root map[string]any, planCode string) map[string]any {
	t.Helper()
	all, ok := root["model_allowances"].(map[string]any)
	if !ok {
		t.Fatalf("model_allowances missing")
	}
	allow, ok := all[planCode].(map[string]any)
	if !ok {
		t.Fatalf("model_allowances[%q] missing", planCode)
	}
	return allow
}

func removeAllowanceMap(t *testing.T, root map[string]any, planCode string) {
	t.Helper()
	all, ok := root["model_allowances"].(map[string]any)
	if !ok {
		t.Fatalf("model_allowances missing")
	}
	delete(all, planCode)
}

func clearAllowanceMap(t *testing.T, root map[string]any, planCode string) {
	t.Helper()
	all, ok := root["model_allowances"].(map[string]any)
	if !ok {
		t.Fatalf("model_allowances missing")
	}
	all[planCode] = map[string]any{}
}

func setPlanField(planCode, field string) func(*testing.T, map[string]any) {
	return func(t *testing.T, root map[string]any) {
		t.Helper()
		mustPlanEntry(t, root, planCode)[field] = 0
	}
}

func TestBuildOpenKodoProviderDataFailClosed(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	type mutation struct {
		name         string
		mutateModels func(*testing.T, map[string]any)
		mutatePlans  func(*testing.T, map[string]any)
	}
	cases := []mutation{
		{name: "lite plan missing", mutatePlans: func(t *testing.T, root map[string]any) {
			removePlanEntry(t, root, "lite")
		}},
		{name: "duplicate lite plan", mutatePlans: func(t *testing.T, root map[string]any) {
			duplicatePlanEntry(t, root, "lite")
		}},
		{name: "lite price zero", mutatePlans: setPlanField("lite", "price_cents")},
		{name: "lite included credits zero", mutatePlans: setPlanField("lite", "included_credits_micros")},
		{name: "lite 5h credits zero", mutatePlans: setPlanField("lite", "credits_per_5h_micros")},
		{name: "lite week credits zero", mutatePlans: setPlanField("lite", "credits_per_week_micros")},
		{name: "missing lite allowance map", mutatePlans: func(t *testing.T, root map[string]any) {
			removeAllowanceMap(t, root, "lite")
		}},
		{name: "empty lite allowances", mutatePlans: func(t *testing.T, root map[string]any) {
			clearAllowanceMap(t, root, "lite")
		}},
		{name: "zero allowance value", mutatePlans: func(t *testing.T, root map[string]any) {
			mustAllowanceMap(t, root, "lite")["glm-5.3"] = 0
		}},
		{name: "negative allowance value", mutatePlans: func(t *testing.T, root map[string]any) {
			mustAllowanceMap(t, root, "lite")["glm-5.3"] = -1
		}},
		{name: "required model removed", mutateModels: func(t *testing.T, root map[string]any) {
			removeModelEntry(t, root, "glm-5.3")
		}},
		{name: "duplicate required model", mutateModels: func(t *testing.T, root map[string]any) {
			duplicateModelEntry(t, root, "glm-5.3")
		}},
		{
			name: "mapped canonical ID collision",
			mutateModels: func(t *testing.T, root map[string]any) {
				collision := cloneFixtureMap(mustModelEntry(t, root, "MiniMax-M4"))
				collision["code"] = "minimax-m4"
				root["models"] = append(root["models"].([]any), collision)
			},
			mutatePlans: func(t *testing.T, root map[string]any) {
				mustAllowanceMap(t, root, "lite")["MiniMax-M4"] = 40000000
				mustAllowanceMap(t, root, "lite")["minimax-m4"] = 40000000
			},
		},
		{name: "required model wrong kind", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["kind"] = "video"
		}},
		{name: "required model inactive", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["is_active"] = false
		}},
		{name: "required model coming soon", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["coming_soon"] = true
		}},
		{name: "required model empty name", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["name"] = ""
		}},
		{name: "required model whitespace name", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["name"] = "   "
		}},
		{name: "required model zero standard input", mutateModels: func(t *testing.T, root map[string]any) {
			m := mustModelEntry(t, root, "glm-5.3")
			m["input_price_micros_per_mtok"] = 0
			m["offpeak_input_price_micros_per_mtok"] = 0
		}},
		{name: "required model zero output", mutateModels: func(t *testing.T, root map[string]any) {
			m := mustModelEntry(t, root, "glm-5.3")
			m["output_price_micros_per_mtok"] = 0
			m["offpeak_output_price_micros_per_mtok"] = 0
		}},
		{name: "required model zero cached input", mutateModels: func(t *testing.T, root map[string]any) {
			m := mustModelEntry(t, root, "glm-5.3")
			m["cached_input_price_micros_per_mtok"] = 0
			m["offpeak_cached_input_price_micros_per_mtok"] = 0
		}},
		{name: "required model negative cache write", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "glm-5.3")["cache_write_price_micros_per_mtok"] = -1
		}},
		{name: "missing model_requests map", mutatePlans: func(t *testing.T, root map[string]any) {
			delete(root, "model_requests")
		}},
		{name: "missing lite model_requests", mutatePlans: func(t *testing.T, root map[string]any) {
			delete(root["model_requests"].(map[string]any), "lite")
		}},
		{name: "missing lite model request entry", mutatePlans: func(t *testing.T, root map[string]any) {
			delete(mustModelRequestMap(t, root, "lite"), "glm-5.3")
		}},
		{name: "zero lite five_hour request count", mutatePlans: func(t *testing.T, root map[string]any) {
			mustModelRequestMap(t, root, "lite")["glm-5.3"].(map[string]any)["five_hour"] = 0
		}},
		{name: "zero lite monthly request count", mutatePlans: func(t *testing.T, root map[string]any) {
			mustModelRequestMap(t, root, "lite")["glm-5.3"].(map[string]any)["monthly"] = 0
		}},
		{name: "required model zero base input with positive offpeak", mutateModels: func(t *testing.T, root map[string]any) {
			mustModelEntry(t, root, "deepseek-v4.1-flash-1017")["input_price_micros_per_mtok"] = 0
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			modelsJSON := []byte(openKodoModelsFixture())
			plansJSON := []byte(openKodoPlansFixture())
			if tc.mutateModels != nil {
				root := decodeFixture(t, openKodoModelsFixture())
				tc.mutateModels(t, root)
				modelsJSON = encodeFixture(t, root)
			}
			if tc.mutatePlans != nil {
				root := decodeFixture(t, openKodoPlansFixture())
				tc.mutatePlans(t, root)
				plansJSON = encodeFixture(t, root)
			}
			data, err := buildViaSource(modelsJSON, plansJSON, now)
			if !errors.Is(err, crawl.ErrEmptyCrawlResult) {
				t.Fatalf("err = %v, want errors.Is ErrEmptyCrawlResult", err)
			}
			if data.Provider.ID != "" || len(data.Plans) != 0 || len(data.Models) != 0 || len(data.Pricing) != 0 || len(data.PlanModels) != 0 {
				t.Fatalf("partial data returned on failure: %+v", data)
			}
		})
	}
}

func TestBuildOpenKodoProviderDataReportsUnmappedRawIDs(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	modelsJSON := []byte(`{"models":[
		{"code":"glm-5","name":"GLM-5","kind":"chat","is_active":true,"provider":"glm","context_window":204800,"max_output":131072,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":1000000,"output_price_micros_per_mtok":3200000,"cached_input_price_micros_per_mtok":200000},
		{"code":"mystery-model-2026","name":"Mystery Model 2026","kind":"chat","is_active":true,"provider":"x","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000}
	]}`)
	plansJSON := []byte(`{"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],"model_allowances":{"lite":{"glm-5":25000000,"mystery-model-2026":10000000}},"model_requests":{"lite":{"glm-5":{"five_hour":100,"monthly":1000},"mystery-model-2026":{"five_hour":40,"monthly":400}}}}`)
	data, err := buildViaSource(modelsJSON, plansJSON, now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.MappingGaps) != 1 || data.MappingGaps[0] != (models.ModelMapGap{Provider: "openkodo", RawID: "mystery-model-2026"}) {
		t.Fatalf("MappingGaps = %+v, want one openkodo:mystery-model-2026", data.MappingGaps)
	}
	found := false
	for _, m := range data.Models {
		if m.ID == "mystery-model-2026" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unmapped model must still be emitted: %+v", data.Models)
	}
}

func TestBuildOpenKodoProviderDataMalformedAndEmpty(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	validModels := []byte(openKodoModelsFixture())
	validPlans := []byte(openKodoPlansFixture())

	cases := []struct {
		name       string
		modelsJSON []byte
		plansJSON  []byte
		wantEmpty  bool
	}{
		{"malformed models JSON", []byte(`{not json`), validPlans, false},
		{"malformed plans JSON", validModels, []byte(`{not json`), false},
		{"empty models object", []byte(`{}`), validPlans, true},
		{"empty plans object", validModels, []byte(`{}`), true},
		{"empty fixture objects", []byte(`{}`), []byte(`{}`), true},
		{"empty models array", []byte(`{"models":[]}`), validPlans, true},
		{"empty plans array", validModels, []byte(`{"plans":[],"model_allowances":{}}`), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := buildViaSource(tc.modelsJSON, tc.plansJSON, now)
			if tc.wantEmpty {
				if !errors.Is(err, crawl.ErrEmptyCrawlResult) {
					t.Fatalf("err = %v, want errors.Is ErrEmptyCrawlResult", err)
				}
				if data.Provider.ID != "" || len(data.Plans) != 0 || len(data.Models) != 0 || len(data.Pricing) != 0 || len(data.PlanModels) != 0 {
					t.Fatalf("partial data returned on failure: %+v", data)
				}
				return
			}
			if err == nil {
				t.Fatal("expected decode error, got nil")
			}
			if errors.Is(err, crawl.ErrEmptyCrawlResult) {
				t.Fatalf("err = %v, must not match ErrEmptyCrawlResult", err)
			}
		})
	}
}

func buildViaSource(modelsJSON []byte, plansJSON []byte, fetchedAt time.Time) (models.ProviderSyncData, error) {
	src := openkodo.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenKodoModelsURL: modelsJSON,
		crawl.OpenKodoPlansURL:  plansJSON,
	}})
	return src.Build(context.Background(), fetchedAt)
}

func TestOpenKodoSourceFetchSemantics(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	src := openkodo.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenKodoModelsURL: []byte(openKodoModelsFixture()),
		crawl.OpenKodoPlansURL:  []byte(openKodoPlansFixture()),
	}})
	if src.ID() != "openkodo" {
		t.Fatalf("src.ID() = %q, want openkodo", src.ID())
	}
	if src.Authoritative() {
		t.Fatal("src.Authoritative() = true, want false")
	}

	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build unexpected error: %v", err)
	}
	if len(data.Models) != 8 {
		t.Fatalf("models = %d, want 8", len(data.Models))
	}
	if len(data.Pricing) != 11 {
		t.Fatalf("pricing = %d, want 11", len(data.Pricing))
	}
	if len(data.PlanModels) != 8 {
		t.Fatalf("PlanModels = %d, want 8", len(data.PlanModels))
	}
	if len(data.Plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(data.Plans))
	}

	for _, tc := range []struct {
		name string
		url  string
	}{
		{"models fetch failure", crawl.OpenKodoModelsURL},
		{"plans fetch failure", crawl.OpenKodoPlansURL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failing := openkodo.New(testutil.FakeFetcher{
				Bodies: map[string][]byte{
					crawl.OpenKodoModelsURL: []byte(openKodoModelsFixture()),
					crawl.OpenKodoPlansURL:  []byte(openKodoPlansFixture()),
				},
				Errs: map[string]error{tc.url: errors.New("down")},
			})
			if _, err := failing.Build(context.Background(), now); err == nil {
				t.Fatalf("expected error when %s fails", tc.name)
			}
		})
	}

	empty := openkodo.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.OpenKodoModelsURL: []byte(`{}`),
		crawl.OpenKodoPlansURL:  []byte(`{}`),
	}})
	if _, err := empty.Build(context.Background(), now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty source err = %v, want ErrEmptyCrawlResult", err)
	}
}
