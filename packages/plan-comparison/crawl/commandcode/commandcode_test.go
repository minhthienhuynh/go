package commandcode_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/commandcode"
	"plancomparison/internal/testutil"
)

func TestOutputTokensForVendor(t *testing.T) {
	cases := []struct {
		vendor string
		want   float64
	}{
		{"MiniMax", 125},
		{"minimax", 125},
		{"Z.AI", 150},
		{"zai", 150},
		{"OpenAI", 160},
		{"Anthropic", 180},
		{"DeepSeek", 200},
		{"", 200},
	}
	for _, tc := range cases {
		if got := commandcode.OutputTokensForVendor(tc.vendor); got != tc.want {
			t.Fatalf("OutputTokensForVendor(%q) = %v, want %v", tc.vendor, got, tc.want)
		}
	}
}

func TestParseCommandCodeGo(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	longWindows := strings.Repeat("01-04 UTC Mon-Fri; ", 10) // > 128 runes

	// Use raw Flight chunk format inside self.__next_f.push([1,"..."]) alongside unescaped props.
	flightPayload := `5:["$","$L10",null,{"models":[` +
		// 1. Go model with timeOfDay (effective <= now -> offPeak) and peak tier >128-rune windows, plus AA numeric score (must be ignored)
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4.1-flash-1017","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"vision":false,"reasoning":true,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":39.5,"codingIndex":38.0,"deal":"$undefined","tiers":[{"rates":{"input":0.20,"output":0.80,"cacheRead":0.02,"cacheWrite":0.05}}],"timeOfDay":{"effective":"2026-10-01T00:00:00Z","offPeak":{"input":0.15,"output":0.60,"cacheRead":0.003,"cacheWrite":0.01},"peak":{"input":0.30,"output":1.20,"cacheRead":0.006,"cacheWrite":0.02},"windows":"` + longWindows + `"}},` +
		// 2. Model with expired free deal (expires < now -> KEEP!)
		`{"id":"ZhipuAI/GLM-5.3-FlashX","slug":"glm-5.3-flashx","name":"GLM-5.3-FlashX","vendor":"Z.AI","minPlanName":"","contextWindow":"$undefined","caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"2026-08-15T00:00:00Z","intelligenceIndex":27.7,"codingIndex":26.1,"deal":{"free":true,"expires":"2026-09-24T23:59:59Z"},"tiers":[{"rates":{"input":0.10,"output":0.40,"cacheRead":0.01,"cacheWrite":"$undefined"}}],"timeOfDay":"$undefined"},` +
		// 3. Model covered by #older-models (first tier only for Qwen 3.7 Flash)
		`{"id":"alibaba/qwen3.7-flash","slug":"qwen3.7-flash","name":"Qwen 3.7 Flash","vendor":"Alibaba","minPlanName":"Go","contextWindow":65536,"caps":{"text":true,"vision":false,"reasoning":false},"releaseDate":"2026-03-01","intelligenceIndex":20.1,"codingIndex":19.0,"deal":"$undefined","tiers":[{"rates":{"input":0.20,"output":1.00,"cacheRead":0.02,"cacheWrite":0}}],"timeOfDay":"$undefined"},` +
		// 4. Paid Go model unlisted in both GoatEstimatesTable and #older-models -> $6 fallback with OpenAI output=160
		`{"id":"openai/gpt-6-mini-unlisted","slug":"gpt-6-mini-unlisted","name":"GPT 6 Mini Unlisted","vendor":"OpenAI","minPlanName":"Go","contextWindow":200000,"caps":{"text":true,"vision":true,"reasoning":true},"releaseDate":"2026-11-01","intelligenceIndex":35.0,"codingIndex":34.0,"deal":"$undefined","tiers":[{"rates":{"input":0.50,"output":2.00,"cacheRead":0.10,"cacheWrite":"$undefined"}}],"timeOfDay":"$undefined"},` +
		// 5. Active free deal (no expires) -> DROP (also appears in GoatEstimatesTable so we test skip!)
		`{"id":"subq/subq-savant-1.4","slug":"subq-savant-1.4","name":"SubQ Savant 1.4","vendor":"SubQ","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-10-10","intelligenceIndex":25.0,"deal":{"free":true,"expires":"$undefined"},"tiers":[{"rates":{"input":0.1,"output":0.2,"cacheRead":0.01}}]},` +
		// 6. Active free deal with future expires -> DROP
		`{"id":"promo/future-free","slug":"future-free","name":"Future Free","vendor":"Promo","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-12-01","intelligenceIndex":21.0,"deal":{"free":true,"expires":"2027-01-01T00:00:00Z"},"tiers":[{"rates":{"input":0.1,"output":0.2,"cacheRead":0.01}}]},` +
		// 7. $0 tier-0 rates -> DROP
		`{"id":"free/zero-rates","slug":"zero-rates","name":"Zero Rates","vendor":"Free","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-11-01","intelligenceIndex":10.0,"tiers":[{"rates":{"input":0,"output":0,"cacheRead":0}}]},` +
		// 8. Higher plan only -> DROP
		`{"id":"anthropic/claude-goat","slug":"claude-goat","name":"Claude GOAT","vendor":"Anthropic","minPlanName":"GOAT","contextWindow":200000,"caps":{"text":true},"releaseDate":"2026-11-01","intelligenceIndex":45.0,"tiers":[{"rates":{"input":3,"output":15,"cacheRead":0.3}}]},` +
		// 9. Stealth vendor / all-nil metadata -> DROP
		`{"id":"stealth/mystery","slug":"mystery","name":"Mystery","vendor":"Stealth","minPlanName":"Go","contextWindow":"$undefined","intelligenceIndex":"$undefined","codingIndex":"$undefined","releaseDate":"$undefined","tiers":[{"rates":{"input":1,"output":2,"cacheRead":0.1}}]},` +
		`{"id":"unknown/all-nil-stealth","slug":"all-nil-stealth","name":"All Nil Stealth","vendor":"Other","minPlanName":"Go","contextWindow":"$undefined","intelligenceIndex":"$undefined","codingIndex":"$undefined","releaseDate":"$undefined","tiers":[{"rates":{"input":1,"output":2,"cacheRead":0.1}}]}` +
		`]}]
` +
		`6:["$","$L11",null,{"rows":[` +
		// Row 0: Direct DeepSeek V4.1 Flash at $10 budgetUsd, effective <= now uses offPeak, non-default inputTokens=1000
		// costPerReq = (1000*0.15 + 200*0.60 + 50000*0.003)/1e6 = (150+120+150)/1e6 = 0.00042
		// exactMonth = 10 / 0.00042 = 23809.5238..., Round3 = 23800
		// 5h = Round3(23809.5238... * 0.3) = 7140, week = Round3(23809.5238... * 0.6) = 14300
		`{"name":"DeepSeek V4.1 Flash","budgetUsd":10,"rates":{"inputCost":0.20,"outputCost":0.80,"cacheReadCost":0.02},"shape":{"inputTokens":1000,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":{"effective":"2026-10-01T00:00:00Z","offPeak":{"inputCost":0.15,"outputCost":0.60,"cacheReadCost":0.003},"peak":{"inputCost":0.30,"outputCost":1.20,"cacheReadCost":0.006}}},` +
		// Row 1: GLM-5.3-FlashX at $7 budgetUsd referencing Row 0's inputTokens=1000 (non-default!) & cacheReadTokens=50000
		// costPerReq = (1000*0.10 + 150*0.40 + 50000*0.01)/1e6 = (100+60+500)/1e6 = 0.00066
		// exactMonth = 7 / 0.00066 = 10606.0606..., Round3 = 10600, 5h = 3180, week = 6360
		`{"name":"GLM-5.3-FlashX","budgetUsd":7,"rates":{"inputCost":0.10,"outputCost":0.40,"cacheReadCost":0.01},"shape":{"inputTokens":"$11:props:rows:0:shape:inputTokens","outputTokens":150,"cacheReadTokens":"$11:props:rows:0:shape:cacheReadTokens"},"timeOfDay":"$undefined"},` +
		// Row 2: Free SubQ Savant 1.4 row must be skipped
		`{"name":"SubQ Savant 1.4","budgetUsd":6,"rates":"$11:props:rows:0:rates","shape":"$11:props:rows:0:shape","timeOfDay":"$undefined"},` +
		// Row 3: full-row Flight reference pointing to Row 2 (SubQ Savant, skipped as free)
		`"$11:props:rows:2"` +
		`],` + strings.Repeat(" ", 70000) + `"fiveHourFraction":0.3,"weeklyFraction":0.6}]
` +
		`7:{"className":"` + strings.Repeat("p-4 ", 80) + `","id":"older-models","children":["x","y","z",{"rows":[` +
		// Tier 1 for Qwen 3.7 Flash (≤ 32K) -> KEEP ($6, DeepSeek/Alibaba default 200 output)
		// costPerReq = (800*0.20 + 200*1.00 + 50000*0.02)/1e6 = (160+200+1000)/1e6 = 0.00136
		// exactMonth = 6 / 0.00136 = 4411.764705..., Round3 = 4410
		`{"name":"Qwen 3.7 Flash (≤ 32K)","rates":{"input":0.20,"output":1.00,"cacheRead":0.02,"cacheWrite":0},"credits":"$$6"},` +
		// Tier 2 for Qwen 3.7 Flash (> 32K) -> SKIP (second tier for same MatchName!)
		`{"name":"Qwen 3.7 Flash (> 32K)","rates":{"input":0.40,"output":2.00,"cacheRead":0.04,"cacheWrite":0},"credits":"$$6"}` +
		`]}]}`

	html := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flightPayload) + `])</script></html>`

	res, err := commandcode.ParseCommandCodeGo(html, now, crawl.CommandCodeGoURL)
	if err != nil {
		t.Fatalf("ParseCommandCodeGo unexpected error: %v", err)
	}

	if len(res.Models) != 4 {
		t.Fatalf("len(Models) = %d, want 4: %+v", len(res.Models), res.Models)
	}

	modelsByID := make(map[string]crawlTestModelView)
	for _, m := range res.Models {
		if m.IntelligenceIndex != nil {
			t.Fatalf("model %q expected nil IntelligenceIndex (must ignore Command Code AA v4), got %v", m.ID, *m.IntelligenceIndex)
		}
		if m.OutputLimit != nil {
			t.Fatalf("model %q expected nil OutputLimit from Command Code, got %v", m.ID, *m.OutputLimit)
		}
		modelsByID[m.ID] = crawlTestModelView{
			ctx: m.ContextWindow,
			rd:  m.ReleaseDate,
			vis: m.SupportsVision,
			rsn: m.SupportsReasoning,
		}
	}

	ds, ok := modelsByID["deepseek-v4.1-flash-1017"]
	if !ok || ds.ctx == nil || *ds.ctx != 128000 || ds.rd != nil || !ds.rsn || ds.vis {
		t.Fatalf("unexpected deepseek-v4.1-flash model: %+v", ds)
	}
	glm, ok := modelsByID["glm-5.3-flashx"]
	if !ok || glm.ctx != nil || glm.rd == nil || *glm.rd != "2026-08-15" || !glm.rsn {
		t.Fatalf("unexpected glm-5.3-flashx model (expired free deal must be kept): %+v", glm)
	}
	if _, ok := modelsByID["qwen3.7-flash"]; !ok {
		t.Fatal("missing qwen3.7-flash from paid models")
	}
	if _, ok := modelsByID["gpt-6-mini-unlisted"]; !ok {
		t.Fatal("missing gpt-6-mini-unlisted from paid models")
	}

	// Pricing check: deepseek-v4.1-flash should have standard (offPeak) + peak (<=128 runes)
	var dsStdFound, dsPeakFound bool
	for _, pr := range res.Pricing {
		if pr.ProviderID != "command-code" {
			t.Fatalf("unexpected ProviderID %q, want command-code", pr.ProviderID)
		}
		if pr.ModelID == "deepseek-v4.1-flash-1017" && pr.Tier == "standard" {
			dsStdFound = true
			if pr.Input != 0.15 || pr.Output != 0.60 || pr.CacheRead != 0.003 || pr.CacheWrite == nil || *pr.CacheWrite != 0.01 {
				t.Fatalf("unexpected ds standard pricing (expected offPeak rates): %+v", pr)
			}
		}
		if pr.ModelID == "deepseek-v4.1-flash-1017" && pr.Tier == "peak" {
			dsPeakFound = true
			if pr.Input != 0.30 || pr.Output != 1.20 || pr.CacheRead != 0.006 {
				t.Fatalf("unexpected ds peak pricing: %+v", pr)
			}
			if pr.PeakSchedule == nil || len([]rune(*pr.PeakSchedule)) > 128 {
				t.Fatalf("peak schedule not truncated to <=128 runes: %v", pr.PeakSchedule)
			}
		}
	}
	if !dsStdFound || !dsPeakFound {
		t.Fatalf("missing deepseek standard=%v or peak=%v pricing rows", dsStdFound, dsPeakFound)
	}

	// Estimates check: all 4 paid models covered (GoatEstimatesTable + #older-models + $6 fallback)
	if len(res.Estimates) != 4 {
		t.Fatalf("len(Estimates) = %d, want 4: %+v", len(res.Estimates), res.Estimates)
	}
	estByID := make(map[string]float64)
	estMap := make(map[string]struct {
		credits float64
		h5      float64
		week    float64
		month   float64
	})
	for _, est := range res.Estimates {
		if est.PlanID != "cmd-go" {
			t.Fatalf("unexpected PlanID %q, want cmd-go", est.PlanID)
		}
		if est.EstPer5h == nil || est.EstPerWeek == nil || est.EstPerMonth == nil {
			t.Fatalf("expected non-nil estimates on %s: %+v", est.ModelID, est)
		}
		estByID[est.ModelID] = *est.EstPerMonth
		estMap[est.ModelID] = struct {
			credits float64
			h5      float64
			week    float64
			month   float64
		}{
			credits: est.MonthlyCreditsUSD,
			h5:      *est.EstPer5h,
			week:    *est.EstPerWeek,
			month:   *est.EstPerMonth,
		}
	}

	dsEst := estMap["deepseek-v4.1-flash-1017"]
	if dsEst.credits != 10 || dsEst.month != 23800 || dsEst.h5 != 7140 || dsEst.week != 14300 {
		t.Fatalf("deepseek-v4.1-flash estimates mismatch: %+v", dsEst)
	}
	glmEst := estMap["glm-5.3-flashx"]
	if glmEst.credits != 7 || glmEst.month != 10600 || glmEst.h5 != 3180 || glmEst.week != 6360 {
		t.Fatalf("glm-5.3-flashx estimates mismatch: %+v", glmEst)
	}
	qwenEst := estMap["qwen3.7-flash"]
	if qwenEst.credits != 6 || qwenEst.month != 4410 {
		t.Fatalf("qwen3.7-flash (#older-models) estimates mismatch: %+v", qwenEst)
	}
	gptEst := estMap["gpt-6-mini-unlisted"]
	// costPerReq = (800*0.50 + 160*2.00 + 50000*0.10)/1e6 = (400+320+5000)/1e6 = 0.00572
	// month = Round3(6 / 0.00572) = 1050
	if gptEst.credits != 6 || gptEst.month != 1050 {
		t.Fatalf("gpt-6-mini-unlisted ($6 fallback) estimates mismatch: %+v", gptEst)
	}

	t.Run("returns ErrEmptyCrawlResult on HTML without models block", func(t *testing.T) {
		_, err := commandcode.ParseCommandCodeGo("<html><body>empty</body></html>", now, crawl.CommandCodeGoURL)
		if !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("err = %v, want errors.Is(_, ErrEmptyCrawlResult)", err)
		}
	})
}

type crawlTestModelView struct {
	ctx *int64
	rd  *string
	vis bool
	rsn bool
}

func mustJSONQuote(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal string: %v", err)
	}
	return string(b)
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

func TestBuildOpenCodeAndCommandCodeProviderData(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	ccFlight := `5:["$","$L10",null,{"models":[` +
		`{"id":"zhipuai/glm-5.3","slug":"glm-5.3","name":"GLM-5.3","vendor":"Z.AI","minPlanName":"Go","contextWindow":200000,"caps":{"text":true,"vision":true,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":39.0,"deal":"$undefined","tiers":[{"rates":{"input":0.5,"output":2.0,"cacheRead":0.05}}],"timeOfDay":"$undefined"}` +
		`]}]
6:["$","$L11",null,{"rows":[` +
		`{"name":"GLM-5.3","budgetUsd":8,"rates":{"inputCost":0.5,"outputCost":2.0,"cacheReadCost":0.05},"shape":{"inputTokens":800,"outputTokens":150,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
	ccHTML := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, ccFlight) + `])</script></html>`

	src := commandcode.New(testutil.FakeFetcher{Bodies: map[string][]byte{crawl.CommandCodeGoURL: []byte(ccHTML)}})
	ccData, err := src.Build(context.Background(), fetchedAt)
	if err != nil {
		t.Fatalf("CommandCode Source.Build: %v", err)
	}
	if ccData.Provider.ID != "command-code" || len(ccData.Plans) != 1 || ccData.Plans[0].ID != "cmd-go" {
		t.Fatalf("unexpected provider/plans: %+v / %+v", ccData.Provider, ccData.Plans)
	}
	if len(ccData.Models) != 1 || ccData.Models[0].ID != "glm-5.3" || ccData.Models[0].IntelligenceIndex != nil {
		t.Fatalf("unexpected Command Code model before enrich: %+v", ccData.Models)
	}

	const q = `\"`
	aaHTML := `<script>[{` + q + `initialModels` + q + `:[` +
		`{` + q + `slug` + q + `:` + q + `glm-5-3` + q + `,` + q + `name` + q + `:` + q + `GLM-5.3 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:31.7,` + q + `intelligenceIndexIsEstimated` + q + `:false}` +
		`]}]</script>`
	mdJSON := []byte(`{"zai":{"models":{"glm-5.3":{"name":"GLM-5.3","release_date":"2026-10-15"}}}}`)

	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.AALeaderboardURL: []byte(aaHTML),
		crawl.ModelsDevURL:     mdJSON,
	}})
	enriched := enricher.Enrich(ccData)
	if enriched.Models[0].IntelligenceIndex == nil || math.Abs(*enriched.Models[0].IntelligenceIndex-31.7) > 1e-9 {
		t.Fatalf("expected enriched IntelligenceIndex 31.7, got %v", enriched.Models[0].IntelligenceIndex)
	}
	if enriched.Models[0].ReleaseDate == nil || *enriched.Models[0].ReleaseDate != "2026-10-15" {
		t.Fatalf("expected enriched ReleaseDate 2026-10-15, got %v", enriched.Models[0].ReleaseDate)
	}
}
