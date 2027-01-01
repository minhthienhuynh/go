package tokenharbor_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/tokenharbor"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

func flightHTML(t *testing.T, chunk string) []byte {
	t.Helper()
	encoded, err := json.Marshal(chunk)
	if err != nil {
		t.Fatalf("marshal flight chunk: %v", err)
	}
	return []byte(`<html><head></head><body><script>self.__next_f.push([1,` + string(encoded) + `])</script></body></html>`)
}

func pricingFixture(t *testing.T) []byte {
	t.Helper()
	props := `{"costs":{
		"glm-5.3-flash":0.00104,"deepseek-v4.1-flash-1017":0.001848,"deepseek-v4.1-flash-1214":0.00154,"deepseek-v4.1-flash":0.001856,
		"gpt-6-luna":0.00083,"claude-haiku-5.5":0.00083,"qwen3.8-flash":0.000998,"qwen4-35b-a3b":0.000534,
		"minimax-m3.1-flash":0.00102,"mimo-v2.6-flash":0.0005824,"muse-ember":0.000732,
		"glm-5.4":0.00944
	},"models":{
		"glm-5.3-flash":{"tier":"agent","label":"GLM 5.3 Flash"},
		"deepseek-v4.1-flash-1017":{"tier":"agent","label":"DeepSeek V4.1 Flash 1017"},
		"deepseek-v4.1-flash-1214":{"tier":"agent","label":"DeepSeek V4.1 Flash 1214"},
		"deepseek-v4.1-flash":{"tier":"free","label":"DeepSeek V4.1 Flash"},
		"gpt-6-luna":{"tier":"agent","label":"GPT-6 Luna"},
		"claude-haiku-5.5":{"tier":"agent","label":"Claude Haiku 5.5"},
		"qwen3.8-flash":{"tier":"agent","label":"Qwen3.8 Flash"},
		"qwen4-35b-a3b":{"tier":"agent","label":"Qwen4 35b A3b"},
		"minimax-m3.1-flash":{"tier":"agent","label":"Minimax M3.1 Flash"},
		"mimo-v2.6-flash":{"tier":"free","label":"MiMo V2.6 Flash"},
		"muse-ember":{"tier":"agent","label":"Muse Ember"},
		"glm-5.4":{"tier":"office","label":"GLM-5.4"}
	},"promos":{"deepseek-v4.1-flash-1214":{"cost":0.000924,"multiple":2}}}`
	return flightHTML(t, "44:[\"$\",\"$L48\",null,"+props+"]\n")
}

func catalogFixture(t *testing.T) []byte {
	t.Helper()
	payload := `{"rows":[
		{"surface":"glm-5.3-flash","label":"GLM 5.3 Flash","family":"z-ai","priceIn":0.15,"priceOut":0.5,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0.03,"write":0},"contextWindow":1000000,"maxOutput":128000},
		{"surface":"deepseek-v4.1-flash-1017","label":"DeepSeek V4.1 Flash 1017","family":"deepseek","priceIn":0.15,"priceOut":0.6,"listIn":0.3,"listOut":1.2,"isFree":false,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0.003,"write":null},"contextWindow":1048576,"maxOutput":128000,"offPeak":{"priceIn":0.075,"priceOut":0.3,"window":"14:00–00:00 UTC","cacheRead":0.0015,"hours":{"startMinuteUtc":840,"endMinuteUtc":1440}}},
		{"surface":"deepseek-v4.1-flash-1214","label":"DeepSeek V4.1 Flash 1214","family":"deepseek","priceIn":0.15,"priceOut":0.6,"listIn":0.3,"listOut":1.2,"isFree":false,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0.003,"write":null},"contextWindow":1048576,"maxOutput":128000,"offPeak":{"priceIn":0.075,"priceOut":0.3,"window":"14:00–00:00 UTC","cacheRead":0.0015,"hours":{"startMinuteUtc":840,"endMinuteUtc":1440}}},
		{"surface":"gpt-6-luna","label":"GPT-6 Luna","family":"openai","priceIn":0.1,"priceOut":0.5,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image","file"],"outputModalities":["text"],"cache":{"read":0.01,"write":0.125},"contextWindow":1050000,"maxOutput":128000},
		{"surface":"claude-haiku-5.5","label":"Claude Haiku 5.5","family":"anthropic","priceIn":0.1,"priceOut":0.5,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image","file"],"outputModalities":["text"],"cache":{"read":0.01,"write":0.125},"contextWindow":1000000,"maxOutput":128000},
		{"surface":"qwen3.8-flash","label":"Qwen3.8 Flash","family":"qwen","priceIn":0.15,"priceOut":0.47,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image","video"],"outputModalities":["text"],"cache":{"read":0.016,"write":0.2},"contextWindow":1000000,"maxOutput":128000},
		{"surface":"qwen4-35b-a3b","label":"Qwen4 35b A3b","family":"qwen","priceIn":0.06,"priceOut":0.36,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image","video"],"outputModalities":["text"],"cache":{"read":0.003,"write":0.075},"contextWindow":1000000,"maxOutput":128000},
		{"surface":"minimax-m3.1-flash","label":"Minimax M3.1 Flash","family":"minimax","priceIn":0.15,"priceOut":0.6,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0.015,"write":null},"contextWindow":1000000,"maxOutput":128000},
		{"surface":"mimo-v2.6-flash","label":"MiMo V2.6 Flash","family":"xiaomi","priceIn":0.14,"priceOut":0.28,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0.0028,"write":null},"contextWindow":1048576,"maxOutput":128000},
		{"surface":"muse-ember","label":"Muse Ember","family":"meta","priceIn":0.07,"priceOut":0.35,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image","file"],"outputModalities":["text"],"cache":{"read":0.002,"write":null},"contextWindow":1048576,"maxOutput":128000}
	],"freeRows":[
		{"surface":"deepseek-v4.1-flash:free","label":"DeepSeek V4.1 Flash","family":"deepseek","priceIn":0,"priceOut":0,"listIn":null,"listOut":null,"isFree":true,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0,"write":null},"contextWindow":1048576,"maxOutput":128000},
		{"surface":"mimo-v2.6-flash:free","label":"MiMo V2.6 Flash","family":"xiaomi","priceIn":0,"priceOut":0,"listIn":null,"listOut":null,"isFree":true,"inputModalities":["text","image"],"outputModalities":["text"],"cache":{"read":0,"write":null},"contextWindow":1048576,"maxOutput":128000}
	],"otherRows":[
		{"surface":"deepseek-v4.1-flash","label":"DeepSeek V4.1 Flash","family":"deepseek","priceIn":0.3,"priceOut":1.2,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text","image"],"outputModalities":"$29:props:freeRows:3:outputModalities","cache":{"read":0.0015,"write":null},"contextWindow":1048576,"maxOutput":128000,"offPeak":{"priceIn":0.15,"priceOut":0.6,"window":"outside Mon-Fri 01:00-04:00 and 06:00-10:00 UTC","hours":{"startMinuteUtc":0,"endMinuteUtc":1440,"peakWindows":[{"startMinuteUtc":60,"endMinuteUtc":240,"days":[1,2,3,4,5]},{"startMinuteUtc":360,"endMinuteUtc":600,"days":[1,2,3,4,5]}]}}},
		{"surface":"muse-ember-1.1","label":"Muse Ember 1.1","family":"meta","priceIn":0,"priceOut":0,"listIn":null,"listOut":null,"isFree":true,"inputModalities":["text","image","file"],"outputModalities":"$29:props:freeRows:0:outputModalities","cache":null,"contextWindow":1048576,"maxOutput":128000}
	]}`
	return flightHTML(t, "29:[\"$\",\"div\",null,{\"rows\":null}]"+payload+"\n")
}

func approxEqual(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func ptrVal(p *float64) float64 {
	if p == nil {
		return math.NaN()
	}
	return *p
}

func TestTokenHarborBuildAgentPass(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	src := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.TokenHarborPricingURL: pricingFixture(t),
		crawl.TokenHarborModelsURL:  catalogFixture(t),
	}})
	if src.ID() != "tokenharbor" || src.Authoritative() {
		t.Fatalf("contract ID=%q authoritative=%v, want tokenharbor/false", src.ID(), src.Authoritative())
	}

	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if data.Provider.ID != "tokenharbor" {
		t.Fatalf("provider ID = %q, want tokenharbor", data.Provider.ID)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "th-agent" || !approxEqual(data.Plans[0].MonthlyCreditUSD, 10) || !approxEqual(data.Plans[0].MonthlyPriceUSD, 1.99) {
		t.Fatalf("plans = %+v, want [th-agent $1.99/$10]", data.Plans)
	}

	wantModels := map[string]bool{
		"glm-5.3-flash": true, "deepseek-v4.1-flash-1017": true, "deepseek-v4.1-flash-1214": true,
		"deepseek-v4.1-flash": true,
		"gpt-6-luna":          true, "claude-haiku-5.5": true, "qwen3.8-flash": true,
		"qwen4-35b-a3b": true, "minimax-m3.1-flash": true, "mimo-v2.6-flash": true,
		"muse-ember": true,
	}
	if len(data.Models) != len(wantModels) {
		t.Fatalf("models = %d, want %d: %+v", len(data.Models), len(wantModels), data.Models)
	}
	byID := map[string]models.AIModel{}
	for _, m := range data.Models {
		if !wantModels[m.ID] {
			t.Fatalf("unexpected model %q (:free routes and non-agent tiers must be skipped)", m.ID)
		}
		byID[m.ID] = m
	}
	if got := byID["deepseek-v4.1-flash-1017"].Slug; got != "deepseek-v4-1-flash-1017" {
		t.Fatalf("DS1017 slug = %q, want deepseek-v4-1-flash-1017", got)
	}
	if !byID["glm-5.3-flash"].SupportsVision {
		t.Fatalf("glm vision should be detected from image modality: %+v", byID["glm-5.3-flash"])
	}
	if byID["muse-ember"].Name != "Muse Ember" {
		t.Fatalf("muse joined name = %q, want Muse Ember (unversioned paid surface, not 1.1)", byID["muse-ember"].Name)
	}

	if len(data.Pricing) != 14 {
		t.Fatalf("pricing rows = %d, want 14 (11 standard + 3 off-peak): %+v", len(data.Pricing), data.Pricing)
	}
	pricingByKey := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		pricingByKey[p.ModelID+":"+string(p.Tier)] = p
	}
	if _, ok := pricingByKey["deepseek-v4.1-flash-1017:peak"]; ok {
		t.Fatal("1017 listIn must not be emitted as a time-of-day peak row")
	}
	// 1017 has listIn/listOut > priceIn/priceOut and no promo, so Agent Pass
	// usage scales to 2x (0.30/1.20/0.006 std, 0.15/0.60/0.003 off-peak).
	if p := pricingByKey["deepseek-v4.1-flash-1017:standard"]; !approxEqual(p.Input, .30) || !approxEqual(p.Output, 1.20) || !approxEqual(p.CacheRead, .006) {
		t.Fatalf("1017 std = %+v", p)
	}
	if p := pricingByKey["deepseek-v4.1-flash-1017:off_peak"]; !approxEqual(p.Input, .15) || !approxEqual(p.Output, .60) || !approxEqual(p.CacheRead, .003) {
		t.Fatalf("1017 offpeak = %+v", p)
	}
	// 1214: promo cost .000924 == raw -> scale 1
	if p := pricingByKey["deepseek-v4.1-flash-1214:standard"]; !approxEqual(p.Input, .15) || !approxEqual(p.Output, .60) || !approxEqual(p.CacheRead, .003) {
		t.Fatalf("1214 std = %+v", p)
	}
	if p := pricingByKey["deepseek-v4.1-flash-1214:off_peak"]; !approxEqual(p.Input, .075) || !approxEqual(p.Output, .30) || !approxEqual(p.CacheRead, .0015) {
		t.Fatalf("1214 offpeak = %+v", p)
	}
	dsStd1017 := pricingByKey["deepseek-v4.1-flash-1017:standard"]
	if dsStd1017.PeakWindows == nil ||
		!reflect.DeepEqual(dsStd1017.PeakWindows.V, []models.PricingWindow{
			{Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinuteUTC: 0, EndMinuteUTC: 840},
		}) {
		t.Fatalf("1017 peak windows = %+v, want daily 00:00–14:00 UTC", dsStd1017.PeakWindows)
	}
	if dsStd1017.PeakSchedule == nil || *dsStd1017.PeakSchedule != "Daily 00:00–14:00 UTC" {
		t.Fatalf("1017 peak schedule = %v", dsStd1017.PeakSchedule)
	}
	dsStd1214 := pricingByKey["deepseek-v4.1-flash-1214:standard"]
	if dsStd1214.PeakWindows == nil ||
		!reflect.DeepEqual(dsStd1214.PeakWindows.V, []models.PricingWindow{
			{Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinuteUTC: 0, EndMinuteUTC: 840},
		}) {
		t.Fatalf("1214 peak windows = %+v, want daily 00:00–14:00 UTC", dsStd1214.PeakWindows)
	}
	if dsStd1214.PeakSchedule == nil || *dsStd1214.PeakSchedule != "Daily 00:00–14:00 UTC" {
		t.Fatalf("1214 peak schedule = %v", dsStd1214.PeakSchedule)
	}
	// DeepSeek published catalog prices (0.30/1.20/0.0015 peak, flat cache hit)
	// stay unscaled even though the estimator cost .001856 differs from raw
	// .001812; the scale is used only for request estimates.
	if p := pricingByKey["deepseek-v4.1-flash:standard"]; !approxEqual(p.Input, 0.3) || !approxEqual(p.Output, 1.2) || !approxEqual(p.CacheRead, 0.0015) {
		t.Fatalf("deepseek std = %+v", p)
	}
	if p := pricingByKey["deepseek-v4.1-flash:off_peak"]; !approxEqual(p.Input, 0.15) || !approxEqual(p.Output, 0.6) || !approxEqual(p.CacheRead, 0.0015) {
		t.Fatalf("deepseek offpeak = %+v", p)
	}
	// Muse published catalog prices (0.07/0.35/0.002) unscaled.
	if p := pricingByKey["muse-ember:standard"]; !approxEqual(p.Input, 0.07) || !approxEqual(p.Output, 0.35) || !approxEqual(p.CacheRead, 0.002) {
		t.Fatalf("muse std = %+v", p)
	}
	// Request estimates still use the effective server cost (0.001856/0.000732).
	if est := data.PlanModels; len(est) == 0 {
		t.Fatal("expected plan estimates")
	}
	for _, e := range data.PlanModels {
		if e.ModelID == "deepseek-v4.1-flash" && (e.EstPerMonth == nil || *e.EstPerMonth != 5387) {
			t.Fatalf("deepseek estimator requests = %+v, want 5387", e.EstPerMonth)
		}
	}
	dsStdBase := pricingByKey["deepseek-v4.1-flash:standard"]
	if dsStdBase.PeakWindows == nil ||
		!reflect.DeepEqual(dsStdBase.PeakWindows.V, []models.PricingWindow{
			{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
			{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
		}) {
		t.Fatalf("base peak windows = %+v", dsStdBase.PeakWindows)
	}
	if glm := pricingByKey["glm-5.3-flash:standard"]; !approxEqual(glm.Input, .15) || !approxEqual(glm.Output, .5) || !approxEqual(glm.CacheRead, .03) {
		t.Fatalf("glm standard pricing = %+v, want 0.15/0.5 cache 0.03", glm)
	}
	if _, ok := pricingByKey["muse-ember-1.1:standard"]; ok {
		t.Fatalf("muse-ember-1.1 must not have a Token Harbor pricing row (free surface only)")
	}
	if haiku := pricingByKey["claude-haiku-5.5:standard"]; !approxEqual(ptrVal(haiku.CacheWrite), 0.125) {
		t.Fatalf("haiku cache_write = %v, want 0.125: %+v", ptrVal(haiku.CacheWrite), haiku)
	}
	unchanged := map[string][3]float64{
		"qwen3.8-flash":      {.15, .47, .016},
		"qwen4-35b-a3b":      {.06, .36, .003},
		"minimax-m3.1-flash": {.15, .6, .015},
		"mimo-v2.6-flash":    {.14, .28, .0028},
	}
	for id, want := range unchanged {
		p := pricingByKey[id+":standard"]
		if !approxEqual(p.Input, want[0]) || !approxEqual(p.Output, want[1]) || !approxEqual(p.CacheRead, want[2]) {
			t.Fatalf("%s standard pricing = %+v, want %v", id, p, want)
		}
	}

	if len(data.PlanModels) != 11 {
		t.Fatalf("estimates = %d, want 11", len(data.PlanModels))
	}
	est := map[string]models.PlanModelEstimate{}
	for _, e := range data.PlanModels {
		if e.PlanID != "th-agent" {
			t.Fatalf("estimate plan = %q, want th-agent", e.PlanID)
		}
		est[e.ModelID] = e
	}
	wantMonth := map[string]float64{
		"glm-5.3-flash": 19230, "deepseek-v4.1-flash-1017": 5411, "deepseek-v4.1-flash-1214": 10822,
		"deepseek-v4.1-flash": 5387,
		"gpt-6-luna":          12048, "claude-haiku-5.5": 12048, "qwen3.8-flash": 10020,
		"qwen4-35b-a3b": 18726, "minimax-m3.1-flash": 9803, "mimo-v2.6-flash": 17170,
		"muse-ember": 13661,
	}
	for id, want := range wantMonth {
		e, ok := est[id]
		if !ok {
			t.Fatalf("missing estimate for %q", id)
		}
		if !approxEqual(ptrVal(e.EstPerMonth), want) {
			t.Fatalf("%s EstPerMonth = %v, want %v", id, ptrVal(e.EstPerMonth), want)
		}
		if e.EstPer5h != nil {
			t.Fatalf("%s EstPer5h = %v, want nil", id, *e.EstPer5h)
		}
	}
	if e := est["glm-5.3-flash"]; !approxEqual(ptrVal(e.BoostMultiple), 2) || !approxEqual(ptrVal(e.BaseEstPerMonth), 9615) || !approxEqual(ptrVal(e.EstPerWeek), 4806) {
		t.Fatalf("glm boost fields = mult %v base %v week %v, want 2/9615/4806", ptrVal(e.BoostMultiple), ptrVal(e.BaseEstPerMonth), ptrVal(e.EstPerWeek))
	}
	if e := est["deepseek-v4.1-flash-1214"]; !approxEqual(ptrVal(e.EstPerMonth), 10822) ||
		!approxEqual(ptrVal(e.EstPerWeek), 2705) || e.BaseEstPerMonth != nil || e.BoostMultiple != nil {
		t.Fatalf("1214 promo estimate = %+v, want month 10822 week 2705 with nil base/boost (price-discount only)", e)
	}
	if e := est["deepseek-v4.1-flash-1017"]; !approxEqual(ptrVal(e.EstPerMonth), 5411) ||
		!approxEqual(ptrVal(e.EstPerWeek), 1352) || e.BaseEstPerMonth != nil || e.BoostMultiple != nil {
		t.Fatalf("1017 base estimate = %+v", e)
	}
	for _, id := range []string{"deepseek-v4.1-flash", "deepseek-v4.1-flash-1017", "qwen3.8-flash", "qwen4-35b-a3b", "claude-haiku-5.5", "gpt-6-luna", "minimax-m3.1-flash", "mimo-v2.6-flash", "muse-ember"} {
		if e := est[id]; e.BoostMultiple != nil || e.BaseEstPerMonth != nil {
			t.Fatalf("%s boost fields must be nil (no active deal), got mult=%v base=%v", id, ptrVal(e.BoostMultiple), ptrVal(e.BaseEstPerMonth))
		}
	}
}

func TestTokenHarborBoostWindowsAreInstantExact(t *testing.T) {
	buildAt := func(at time.Time) map[string]models.PlanModelEstimate {
		src := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
			crawl.TokenHarborPricingURL: pricingFixture(t),
			crawl.TokenHarborModelsURL:  catalogFixture(t),
		}})
		data, err := src.Build(context.Background(), at)
		if err != nil {
			t.Fatalf("Build at %s: %v", at.Format(time.RFC3339), err)
		}
		est := make(map[string]models.PlanModelEstimate, len(data.PlanModels))
		for _, e := range data.PlanModels {
			est[e.ModelID] = e
		}
		return est
	}

	// qwen3.8-flash window is [2026-09-20T13:00Z, 2026-10-04T13:00Z) in script module 512376.
	if e := buildAt(time.Date(2026, 9, 20, 12, 59, 0, 0, time.UTC))["qwen3.8-flash"]; ptrVal(e.EstPerMonth) != 10020 || e.BoostMultiple != nil {
		t.Fatalf("qwen3.8 before window = %+v, want 10020 unboosted", e)
	}
	if e := buildAt(time.Date(2026, 9, 20, 13, 0, 0, 0, time.UTC))["qwen3.8-flash"]; ptrVal(e.EstPerMonth) != 20040 || ptrVal(e.BoostMultiple) != 2 || ptrVal(e.BaseEstPerMonth) != 10020 {
		t.Fatalf("qwen3.8 at window start = %+v, want 20040 boosted (base 10020)", e)
	}
	if e := buildAt(time.Date(2026, 10, 4, 13, 0, 0, 0, time.UTC))["qwen3.8-flash"]; ptrVal(e.EstPerMonth) != 10020 || e.BoostMultiple != nil {
		t.Fatalf("qwen3.8 at window end = %+v, want 10020 unboosted", e)
	}

	// deepseek-v4.1-flash window ends 2026-09-24T00:00Z exclusive in the script.
	if e := buildAt(time.Date(2026, 9, 23, 23, 59, 0, 0, time.UTC))["deepseek-v4.1-flash"]; ptrVal(e.EstPerMonth) != 10774 || ptrVal(e.BoostMultiple) != 2 || ptrVal(e.BaseEstPerMonth) != 5387 {
		t.Fatalf("deepseek-v4.1-flash before window end = %+v, want 10774 boosted (base 5387)", e)
	}
	if e := buildAt(time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC))["deepseek-v4.1-flash"]; ptrVal(e.EstPerMonth) != 5387 || e.BoostMultiple != nil {
		t.Fatalf("deepseek-v4.1-flash at window end = %+v, want 5387 unboosted", e)
	}
}

func TestTokenHarborSkipsAllZeroCatalogPricing(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	props := `{"costs":{"paid-zero":0.001},"models":{"paid-zero":{"tier":"agent","label":"Paid Zero"}},"promos":{}}`
	catalog := `{"rows":[{"surface":"paid-zero","label":"Catalog Paid Zero","priceIn":0,"priceOut":0,"cache":{"read":0,"write":null},"contextWindow":1000000,"maxOutput":128000}]}`
	src := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.TokenHarborPricingURL: flightHTML(t, "44:[\"$\",\"$L48\",null,"+props+"]\n"),
		crawl.TokenHarborModelsURL:  flightHTML(t, catalog+"\n"),
	}})

	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.Models) != 1 {
		t.Fatalf("models = %d, want 1", len(data.Models))
	}
	if data.Models[0].Name != "Catalog Paid Zero" {
		t.Fatalf("model name = %q, want the catalog row label %q", data.Models[0].Name, "Catalog Paid Zero")
	}
	if len(data.PlanModels) != 1 || !approxEqual(ptrVal(data.PlanModels[0].EstPerMonth), 10000) {
		t.Fatalf("estimates = %+v, want 1 with EstPerMonth=10000", data.PlanModels)
	}
	if len(data.Pricing) != 0 {
		t.Fatalf("pricing rows = %d, want 0: %+v", len(data.Pricing), data.Pricing)
	}
}

func TestTokenHarborNonPositivePromoCostStillGetsBoost(t *testing.T) {
	props := `{"costs":{"deepseek-v4.1-flash":0.001856},"models":{"deepseek-v4.1-flash":{"tier":"free","label":"DeepSeek V4.1 Flash"}},"promos":{"deepseek-v4.1-flash":{"cost":0,"multiple":2}}}`
	src := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.TokenHarborPricingURL: flightHTML(t, "44:[\"$\",\"$L48\",null,"+props+"]\n"),
		crawl.TokenHarborModelsURL:  catalogFixture(t),
	}})
	data, err := src.Build(context.Background(), time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	est := map[string]models.PlanModelEstimate{}
	for _, e := range data.PlanModels {
		est[e.ModelID] = e
	}
	e, ok := est["deepseek-v4.1-flash"]
	if !ok {
		t.Fatalf("missing estimate for deepseek-v4.1-flash: %+v", data.PlanModels)
	}
	// The promo cost is non-positive, so the effective cost stays the base
	// cost; the active allowance boost must still apply.
	if e.BoostMultiple == nil || !approxEqual(*e.BoostMultiple, 2) {
		t.Fatalf("deepseek boost multiple = %v, want 2", e.BoostMultiple)
	}
	if !approxEqual(ptrVal(e.BaseEstPerMonth), 5387) {
		t.Fatalf("deepseek BaseEstPerMonth = %v, want 5387", ptrVal(e.BaseEstPerMonth))
	}
	if !approxEqual(ptrVal(e.EstPerMonth), 10774) {
		t.Fatalf("deepseek EstPerMonth = %v, want 10774", ptrVal(e.EstPerMonth))
	}
}

func TestTokenHarborCacheWriteUsesPublishedCatalogPrices(t *testing.T) {
	props := `{"costs":{"cache-write-model":0.00166},"models":{"cache-write-model":{"tier":"agent","label":"Cache Write Model"}},"promos":{}}`
	catalog := `{"rows":[{"surface":"cache-write-model","label":"Cache Write Model","priceIn":0.1,"priceOut":0.5,"cache":{"read":0.01,"write":0.125},"contextWindow":1048576,"maxOutput":128000,"offPeak":{"priceIn":0.05,"priceOut":0.25,"cacheRead":0.005,"window":"14:00–00:00 UTC"}}]}`
	src := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.TokenHarborPricingURL: flightHTML(t, "44:[\"$\",\"$L48\",null,"+props+"]\n"),
		crawl.TokenHarborModelsURL:  flightHTML(t, catalog+"\n"),
	}})
	data, err := src.Build(context.Background(), time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	byKey := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		byKey[p.ModelID+":"+string(p.Tier)] = p
	}
	std, okStd := byKey["cache-write-model:standard"]
	if !okStd {
		t.Fatalf("missing standard pricing row: %+v", data.Pricing)
	}
	if !approxEqual(std.Input, 0.1) || !approxEqual(std.Output, 0.5) || !approxEqual(std.CacheRead, 0.01) || !approxEqual(ptrVal(std.CacheWrite), 0.125) {
		t.Fatalf("cache-write standard = %+v, want input 0.1 output 0.5 cache_read 0.01 cache_write 0.125", std)
	}
	off, okOff := byKey["cache-write-model:off_peak"]
	if !okOff {
		t.Fatalf("missing off_peak pricing row: %+v", data.Pricing)
	}
	if !approxEqual(off.Input, 0.05) || !approxEqual(off.Output, 0.25) || !approxEqual(off.CacheRead, 0.005) || !approxEqual(ptrVal(off.CacheWrite), 0.125) {
		t.Fatalf("cache-write off_peak = %+v, want input 0.05 output 0.25 cache_read 0.005 cache_write 0.125", off)
	}
}

func TestTokenHarborBuildEmptyAndErrors(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	emptySrc := tokenharbor.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.TokenHarborPricingURL: flightHTML(t, "no estimator props here"),
		crawl.TokenHarborModelsURL:  catalogFixture(t),
	}})
	if _, err := emptySrc.Build(context.Background(), now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty pricing err = %v, want ErrEmptyCrawlResult", err)
	}

	boom := errors.New("upstream down")
	errSrc := tokenharbor.New(testutil.FakeFetcher{Errs: map[string]error{crawl.TokenHarborPricingURL: boom}})
	if _, err := errSrc.Build(context.Background(), now); !errors.Is(err, boom) {
		t.Fatalf("fetch err = %v, want propagated %v", err, boom)
	}
}
