package commandcode_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/commandcode"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

func TestOutputTokensForVendor(t *testing.T) {
	cases := []struct {
		vendor string
		want   float64
	}{
		{"MiniMax", 125},
		{"minimax", 125},
		{"Z.AI", 150},
		{"Z AI", 150},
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
	windows := "01–04 & 06–10 UTC, Mon–Fri"

	// Use raw Flight chunk format inside self.__next_f.push([1,"..."]) alongside unescaped props.
	flightPayload := `5:["$","$L10",null,{"models":[` +
		// 1. Go model with timeOfDay (effective <= now -> offPeak) and peak tier windows, plus AA numeric score (must be ignored)
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"vision":false,"reasoning":true,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":39.5,"codingIndex":38.0,"deal":"$undefined","tiers":[{"rates":{"input":0.20,"output":0.80,"cacheRead":0.02,"cacheWrite":0.05}}],"timeOfDay":{"effective":"2026-10-01T00:00:00Z","offPeak":{"input":0.15,"output":0.60,"cacheRead":0.003,"cacheWrite":0.01},"peak":{"input":0.30,"output":1.20,"cacheRead":0.006,"cacheWrite":0.02},"windows":"` + windows + `"}},` +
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

	ds, ok := modelsByID["deepseek-v4.1-flash-1214"]
	if !ok || ds.ctx == nil || *ds.ctx != 128000 || ds.rd != nil || !ds.rsn || ds.vis {
		t.Fatalf("unexpected deepseek-v4.1-flash model: %+v", ds)
	}
	glm, ok := modelsByID["glm-5.3-flashx"]
	if !ok || glm.ctx != nil || glm.rd != nil || !glm.rsn {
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
		if pr.ModelID == "deepseek-v4.1-flash-1214" && pr.Tier == "standard" {
			dsStdFound = true
			if pr.Input != 0.15 || pr.Output != 0.60 || pr.CacheRead != 0.003 || pr.CacheWrite == nil || *pr.CacheWrite != 0.01 {
				t.Fatalf("unexpected ds standard pricing (expected offPeak rates): %+v", pr)
			}
		}
		if pr.ModelID == "deepseek-v4.1-flash-1214" && pr.Tier == "peak" {
			dsPeakFound = true
			if pr.Input != 0.30 || pr.Output != 1.20 || pr.CacheRead != 0.006 {
				t.Fatalf("unexpected ds peak pricing: %+v", pr)
			}
			if pr.PeakWindows == nil ||
				!reflect.DeepEqual(pr.PeakWindows.V, []models.PricingWindow{
					{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
					{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
				}) {
				t.Fatalf("deepseek peak windows = %+v", pr.PeakWindows)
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

	dsEst := estMap["deepseek-v4.1-flash-1214"]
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

func goatTestGoHTML(t *testing.T) []byte {
	t.Helper()
	flight := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":"$undefined","deal":"$undefined","tiers":[{"rates":{"input":0.20,"output":0.80,"cacheRead":0.02}}],"timeOfDay":"$undefined"},` +
		`{"id":"anthropic/claude-goat","slug":"claude-goat","name":"Claude GOAT","vendor":"Anthropic","minPlanName":"GOAT","contextWindow":200000,"caps":{"text":true},"releaseDate":"2026-11-01","intelligenceIndex":45.0,"deal":"$undefined","tiers":[{"rates":{"input":3,"output":15,"cacheRead":0.3}}],"timeOfDay":"$undefined"},` +
		`{"id":"typesafe/jev-1.14.0","slug":"jev-1.14.0","name":"Jev 1.14.0","vendor":"Typesafe","minPlanName":"GOAT","decision":true,"contextWindow":262000,"caps":{"text":true},"releaseDate":"2026-11-30","intelligenceIndex":40.0,"deal":"$undefined","tiers":[{"rates":{"input":0.042,"output":0,"cacheRead":0}}],"timeOfDay":"$undefined"},` +
		`{"id":"alibaba/qwen3.7-flash","slug":"qwen3.7-flash","name":"Qwen 3.7 Flash","vendor":"Alibaba","minPlanName":"Go","contextWindow":65536,"caps":{"text":true},"releaseDate":"2026-03-01","intelligenceIndex":20.0,"deal":"$undefined","tiers":[{"rates":{"input":0.20,"output":1.00,"cacheRead":0.02}}],"timeOfDay":"$undefined"}` +
		`]}]` +
		`6:["$","$L11",null,{"rows":[` +
		`{"name":"DeepSeek V4.1 Flash","budgetUsd":10,"rates":{"inputCost":0.15,"outputCost":0.60,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]` +
		`7:{"className":"p-4","id":"older-models","children":["x","y","z",{"rows":[` +
		`{"name":"Qwen 3.7 Flash (≤ 32K)","rates":{"input":0.20,"output":1.00,"cacheRead":0.02},"credits":"$$6"}` +
		`]}]}`
	return []byte(`<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`)
}

func goatTestGoatHTML(t *testing.T) []byte {
	t.Helper()
	flight := `5:["$","$L10",null,{"rows":[` +
		`{"name":"DeepSeek V4.1 Flash","budgetUsd":100,"rates":{"inputCost":0.15,"outputCost":0.60,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"},` +
		`{"name":"Claude GOAT","budgetUsd":20,"rates":{"inputCost":3,"outputCost":15,"cacheReadCost":0.3},"shape":{"inputTokens":800,"outputTokens":180,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.2,"weeklyFraction":0.5}]` +
		`6:{"className":"p-4","id":"older-models","children":["x","y","z",{"rows":[` +
		`{"name":"Qwen 3.7 Flash (≤ 32K)","rates":{"input":0.20,"output":1.00,"cacheRead":0.02},"credits":"$$20"}` +
		`]}]}`
	return []byte(`<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`)
}

func TestParseCommandCodeGoSkipsDecisionModels(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	flight := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/chat-a","slug":"chat-a","name":"Chat A","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-12-01","decision":false,"tiers":[{"rates":{"input":0.2,"output":0.8,"cacheRead":0.02}}]},` +
		`{"id":"deepseek/chat-b","slug":"chat-b","name":"Chat B","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-12-01","tiers":[{"rates":{"input":0.2,"output":0.8,"cacheRead":0.02}}]},` +
		`{"id":"typesafe/jev","slug":"jev","name":"Jev","vendor":"Typesafe","minPlanName":"Go","contextWindow":32000,"caps":{"text":true},"releaseDate":"2026-09-15","decision":true,"tiers":[{"rates":{"input":0.042,"output":0,"cacheRead":0}}]}` +
		`]}]
`
	html := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`

	res, err := commandcode.ParseCommandCodeGo(html, now, crawl.CommandCodeGoURL)
	if err != nil {
		t.Fatalf("ParseCommandCodeGo unexpected error: %v", err)
	}
	gotModels := map[string]bool{}
	for _, m := range res.Models {
		gotModels[m.ID] = true
	}
	if len(res.Models) != 2 || !gotModels["chat-a"] || !gotModels["chat-b"] || gotModels["jev"] {
		t.Fatalf("Models = %+v, want only chat models chat-a and chat-b", res.Models)
	}
	for _, pr := range res.Pricing {
		if pr.ModelID == "jev" {
			t.Fatalf("decision model must have no pricing row: %+v", pr)
		}
	}
	for _, est := range res.Estimates {
		if est.ModelID == "jev" {
			t.Fatalf("decision model must have no estimate row: %+v", est)
		}
	}
}

func TestParseCommandCodeGoResolvesCatalogPropRefs(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	flightPayload := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash-1214","name":"DeepSeek V4.1 Flash 1214","vendor":"DeepSeek","minPlanName":"Go","contextWindow":1000000,"caps":{"text":true,"vision":true,"reasoning":true},"releaseDate":"2026-12-14","intelligenceIndex":40.6,"deal":"$undefined","tiers":[{"rates":{"input":0.15,"output":0.6,"cacheRead":0.003}}],"timeOfDay":{"effective":"2026-08-16T16:00:00Z","offPeak":{"input":0.15,"output":0.6,"cacheRead":0.003},"peak":{"input":0.3,"output":1.2,"cacheRead":0.006}}},` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash","name":"DeepSeek V4.1 Flash (latest)","vendor":"DeepSeek","minPlanName":"Go","caps":"$c:props:models:0:caps","tiers":"$c:props:models:0:tiers","timeOfDay":"$c:props:models:0:timeOfDay","scheduledChange":"$c:props:models:0:scheduledChange"},` +
		`{"id":"z-ai/glm-5.3-flash","slug":"glm-5-3-flash","name":"GLM-5.3 Flash","vendor":"Z AI","minPlanName":"Go","contextWindow":200000,"caps":"$c:props:models:0:caps","releaseDate":"2026-11-01","deal":"$undefined","tiers":"$c:props:models:0:tiers","timeOfDay":"$c:props:models:0:timeOfDay"}` +
		`]}]
`
	html := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flightPayload) + `])</script></html>`

	res, err := commandcode.ParseCommandCodeGo(html, now, crawl.CommandCodeGoURL)
	if err != nil {
		t.Fatalf("ParseCommandCodeGo unexpected error: %v", err)
	}
	if len(res.Models) != 2 {
		t.Fatalf("len(Models) = %d, want 2: %+v", len(res.Models), res.Models)
	}
	var glmModel *models.AIModel
	for i := range res.Models {
		if res.Models[i].ID == "glm-5.3-flash" {
			glmModel = &res.Models[i]
		}
	}
	if glmModel == nil || !glmModel.SupportsVision || !glmModel.SupportsReasoning {
		t.Fatalf("ref-resolved caps missing on glm-5.3-flash: %+v", glmModel)
	}
	var std, peak *models.ModelPricing
	for i := range res.Pricing {
		pr := &res.Pricing[i]
		if pr.ModelID != "glm-5.3-flash" {
			continue
		}
		if pr.Tier == models.TierStandard {
			std = pr
		}
		if pr.Tier == models.TierPeak {
			peak = pr
		}
	}
	if std == nil || std.Input != 0.15 || std.Output != 0.6 || std.CacheRead != 0.003 {
		t.Fatalf("glm-5.3-flash standard pricing = %+v, want ref-resolved 0.15/0.6/0.003", std)
	}
	if peak == nil || peak.Input != 0.3 || peak.Output != 1.2 || peak.CacheRead != 0.006 {
		t.Fatalf("glm-5.3-flash peak pricing = %+v, want ref-resolved 0.3/1.2/0.006", peak)
	}
}

func TestParseCommandCodeGoBudgetSteps(t *testing.T) {
	catalog := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash-1214","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":1000000,"caps":{"text":true,"vision":true,"reasoning":true},"releaseDate":"2026-12-14","deal":"$undefined","tiers":[{"rates":{"input":0.15,"output":0.6,"cacheRead":0.003}}],"timeOfDay":"$undefined"}` +
		`]}]
`
	htmlForSteps := func(steps string) string {
		flight := catalog + `6:["$","$L11",null,{"rows":[` +
			`{"name":"DeepSeek V4.1 Flash","budgetUsd":99,"budgetSteps":` + steps + `,"rates":{"inputCost":0.15,"outputCost":0.6,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
			`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
		return `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`
	}
	monthFor := func(now time.Time, steps string) float64 {
		t.Helper()
		res, err := commandcode.ParseCommandCodeGo(htmlForSteps(steps), now, crawl.CommandCodeGoURL)
		if err != nil {
			t.Fatalf("ParseCommandCodeGo: %v", err)
		}
		if len(res.Estimates) != 1 || res.Estimates[0].EstPerMonth == nil {
			t.Fatalf("estimates = %+v, want one monthly estimate", res.Estimates)
		}
		return *res.Estimates[0].EstPerMonth
	}
	steps := `[{"at":"1970-01-01T00:00:00.000Z","budgetUsd":6},{"at":"2026-10-15T12:30:00Z","budgetUsd":60}]`
	if got := monthFor(time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), steps); got != 15400 {
		t.Fatalf("pre-step monthly estimate = %v, want 15400 (budget $6)", got)
	}
	if got := monthFor(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC), steps); got != 154000 {
		t.Fatalf("post-step monthly estimate = %v, want 154000 (budget $60)", got)
	}
	future := `[{"at":"2030-01-01T00:00:00Z","budgetUsd":60}]`
	if got := monthFor(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC), future); got != 254000 {
		t.Fatalf("future-step fallback monthly estimate = %v, want 254000 (row budget $99)", got)
	}
}

func TestCommandCodePeakScheduleTruncated(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	longWindows := strings.Repeat("x", 200)

	flightPayload := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"tiers":[{"rates":{"input":0.20,"output":0.80,"cacheRead":0.02}}],"timeOfDay":{"effective":"2026-10-01T00:00:00Z","offPeak":{"input":0.15,"output":0.60,"cacheRead":0.003},"peak":{"input":0.30,"output":1.20,"cacheRead":0.006},"windows":"` + longWindows + `"}}` +
		`]}]
`
	html := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flightPayload) + `])</script></html>`

	res, err := commandcode.ParseCommandCodeGo(html, now, crawl.CommandCodeGoURL)
	if err != nil {
		t.Fatalf("ParseCommandCodeGo unexpected error: %v", err)
	}

	var peak *models.ModelPricing
	for i := range res.Pricing {
		if res.Pricing[i].Tier == models.TierPeak {
			peak = &res.Pricing[i]
		}
	}
	if peak == nil {
		t.Fatal("missing peak pricing row")
	}
	if peak.PeakWindows != nil {
		t.Fatalf("malformed windows must leave PeakWindows nil, got %+v", peak.PeakWindows)
	}
	if peak.PeakSchedule == nil || len([]rune(*peak.PeakSchedule)) != 128 {
		t.Fatalf("peak schedule = %v, want exactly 128 runes", peak.PeakSchedule)
	}
}

func TestBuildProviderDataWithGoatPage(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	src := commandcode.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.CommandCodeGoURL:   goatTestGoHTML(t),
		crawl.CommandCodeGoatURL: goatTestGoatHTML(t),
	}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.Plans) != 2 || data.Plans[0].ID != "cmd-go" || data.Plans[1].ID != "cmd-goat" {
		t.Fatalf("Plans = %+v, want [cmd-go cmd-goat]", data.Plans)
	}

	modelIDs := map[string]bool{}
	for _, m := range data.Models {
		modelIDs[m.ID] = true
	}
	for _, want := range []string{"deepseek-v4.1-flash-1214", "claude-goat", "qwen3.7-flash"} {
		if !modelIDs[want] {
			t.Fatalf("missing union model %q in %+v", want, data.Models)
		}
	}
	if modelIDs["jev-1.14.0"] {
		t.Fatalf("decision model jev-1.14.0 must be excluded: %+v", data.Models)
	}
	hasClaudePricing := false
	for _, pr := range data.Pricing {
		if pr.ProviderID == "command-code" && pr.ModelID == "claude-goat" && pr.Input == 3 {
			hasClaudePricing = true
		}
	}
	if !hasClaudePricing {
		t.Fatalf("missing command-code pricing for claude-goat: %+v", data.Pricing)
	}

	est := map[string]float64{}
	estWeek := map[string]float64{}
	for _, e := range data.PlanModels {
		if e.EstPerMonth != nil {
			est[e.PlanID+"|"+e.ModelID] = *e.EstPerMonth
		}
		if e.EstPerWeek != nil {
			estWeek[e.PlanID+"|"+e.ModelID] = *e.EstPerWeek
		}
	}
	// DS Go: budget $10, cost (800*.15+200*.60+50000*.003)/1e6 = .00039 -> 25600
	// DS GOAT: budget $100, fractions .2/.5 -> 256000, week 128000
	if est["cmd-go|deepseek-v4.1-flash-1214"] != 25600 {
		t.Fatalf("DS cmd-go est = %v, want 25600: %+v", est["cmd-go|deepseek-v4.1-flash-1214"], data.PlanModels)
	}
	if est["cmd-goat|deepseek-v4.1-flash-1214"] != 256000 || estWeek["cmd-goat|deepseek-v4.1-flash-1214"] != 128000 {
		t.Fatalf("DS cmd-goat est/week = %v/%v, want 256000/128000", est["cmd-goat|deepseek-v4.1-flash-1214"], estWeek["cmd-goat|deepseek-v4.1-flash-1214"])
	}
	// Claude GOAT: budget $20, cost (800*3+180*15+50000*.3)/1e6 = .0201 -> 995; no cmd-go estimate
	if est["cmd-goat|claude-goat"] != 995 {
		t.Fatalf("Claude GOAT cmd-goat est = %v, want 995", est["cmd-goat|claude-goat"])
	}
	if _, ok := est["cmd-go|claude-goat"]; ok {
		t.Fatalf("Claude GOAT must not have a cmd-go estimate: %+v", data.PlanModels)
	}
	// Qwen older models: Go credits $6 -> 4410; GOAT credits $20 -> 14700 (cost .00136)
	if est["cmd-go|qwen3.7-flash"] != 4410 {
		t.Fatalf("Qwen cmd-go est = %v, want 4410", est["cmd-go|qwen3.7-flash"])
	}
	if est["cmd-goat|qwen3.7-flash"] != 14700 {
		t.Fatalf("Qwen cmd-goat est = %v, want 14700", est["cmd-goat|qwen3.7-flash"])
	}
	// Jev: decision model -> excluded from pricing and estimates too.
	for _, e := range data.PlanModels {
		if e.ModelID == "jev-1.14.0" {
			t.Fatalf("decision model Jev must have no estimate rows: %+v", e)
		}
	}
	for _, pr := range data.Pricing {
		if pr.ModelID == "jev-1.14.0" {
			t.Fatalf("decision model Jev must have no pricing rows: %+v", pr)
		}
	}
}

func TestBuildProviderDataGoatPageDegrades(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	src := commandcode.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.CommandCodeGoURL: goatTestGoHTML(t),
	}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build without goat page must degrade, got err: %v", err)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "cmd-go" {
		t.Fatalf("Plans = %+v, want [cmd-go] only", data.Plans)
	}
	for _, e := range data.PlanModels {
		if e.PlanID == "cmd-goat" {
			t.Fatalf("degraded payload must have no cmd-goat estimates: %+v", e)
		}
	}
}

func TestBuildProviderDataGoatFetchErrorDegrades(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	src := commandcode.New(testutil.FakeFetcher{
		Bodies: map[string][]byte{crawl.CommandCodeGoURL: goatTestGoHTML(t)},
		Errs:   map[string]error{crawl.CommandCodeGoatURL: errors.New("goat down")},
	})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build with goat fetch error must degrade, got err: %v", err)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "cmd-go" {
		t.Fatalf("Plans = %+v, want [cmd-go] only", data.Plans)
	}
}

func TestBuildProviderDataGoatZeroTableMatchDegrades(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	flight := `5:["$","$L10",null,{"rows":[` +
		`{"name":"No Such Model","budgetUsd":100,"rates":{"inputCost":0.15,"outputCost":0.60,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.2,"weeklyFraction":0.5}]`
	goatHTML := []byte(`<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`)
	src := commandcode.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.CommandCodeGoURL:   goatTestGoHTML(t),
		crawl.CommandCodeGoatURL: goatHTML,
	}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "cmd-go" {
		t.Fatalf("zero-match goat table must degrade to Go-only, Plans = %+v", data.Plans)
	}
	for _, e := range data.PlanModels {
		if e.PlanID == "cmd-goat" {
			t.Fatalf("degraded payload must have no cmd-goat estimates: %+v", e)
		}
	}
}

func TestBuildProviderDataGoatMissingRatesFallsBack(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	flight := `5:["$","$L10",null,{"rows":[` +
		`{"name":"DeepSeek V4.1 Flash","budgetUsd":100,"rates":"$undefined","shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"},` +
		`{"name":"Claude GOAT","budgetUsd":20,"rates":{"inputCost":3,"outputCost":15,"cacheReadCost":0.3},"shape":{"inputTokens":800,"outputTokens":180,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.2,"weeklyFraction":0.5}]`
	goatHTML := []byte(`<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`)
	src := commandcode.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.CommandCodeGoURL:   goatTestGoHTML(t),
		crawl.CommandCodeGoatURL: goatHTML,
	}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(data.Plans) != 2 || data.Plans[1].ID != "cmd-goat" {
		t.Fatalf("Plans = %+v, want [cmd-go cmd-goat]", data.Plans)
	}
	// DS row has no rates tuple: not covered by the table, so the fallback
	// loop prices it from catalog rates (.20/.80/.02) at the $20 fallback:
	// cost = (800*.2 + 200*.8 + 50000*.02)/1e6 = .00132 -> 20/.00132 = 15200
	found := false
	for _, e := range data.PlanModels {
		if e.PlanID == "cmd-goat" && e.ModelID == "deepseek-v4.1-flash-1214" {
			found = true
			if e.EstPerMonth == nil || *e.EstPerMonth != 15200 {
				t.Fatalf("DS cmd-goat fallback est = %+v, want 15200", e)
			}
		}
	}
	if !found {
		t.Fatalf("DS cmd-goat fallback estimate missing: %+v", data.PlanModels)
	}
}

func TestBuildProviderDataGoatSkipsZeroOutputCacheTableRow(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	flight := `5:["$","$L10",null,{"models":[` +
		`{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4-1-flash","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true},"releaseDate":"2026-12-01","tiers":[{"rates":{"input":0.20,"output":0.80,"cacheRead":0.02}}],"timeOfDay":"$undefined"},` +
		`{"id":"typesafe/jev-1.14.0","slug":"jev-1.14.0","name":"Jev 1.14.0","vendor":"Typesafe","minPlanName":"Go","contextWindow":262000,"caps":{"text":true},"releaseDate":"2026-11-30","tiers":[{"rates":{"input":0.042,"output":0,"cacheRead":0}}],"timeOfDay":"$undefined"}` +
		`]}]` +
		`6:["$","$L11",null,{"rows":[` +
		`{"name":"DeepSeek V4.1 Flash","budgetUsd":10,"rates":{"inputCost":0.15,"outputCost":0.60,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"},` +
		`{"name":"Jev 1.14.0","budgetUsd":10,"rates":{"inputCost":0.042,"outputCost":0,"cacheReadCost":0},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
	html := `<html><script>self.__next_f.push([1,` + mustJSONQuote(t, flight) + `])</script></html>`
	res, err := commandcode.ParseCommandCodeGo(html, now, crawl.CommandCodeGoURL)
	if err != nil {
		t.Fatalf("ParseCommandCodeGo: %v", err)
	}
	for _, est := range res.Estimates {
		if est.ModelID == "jev-1.14.0" {
			t.Fatalf("zero-output/cache table row must not receive an estimate or fallback: %+v", est)
		}
	}
	if len(res.Estimates) != 1 || res.Estimates[0].ModelID != "deepseek-v4.1-flash-1214" {
		t.Fatalf("estimates = %+v, want only DeepSeek", res.Estimates)
	}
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
