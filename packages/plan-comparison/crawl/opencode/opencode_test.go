package opencode_test

import (
	"reflect"
	"testing"

	"plancomparison/crawl/opencode"
	"plancomparison/models"
)

func TestMatchNameAndNormalizeName(t *testing.T) {
	if models.NormalizeName("GLM-5.3-Flash") != models.NormalizeName("glm 5.3 flash") {
		t.Fatalf("NormalizeName mismatch: %q vs %q", models.NormalizeName("GLM-5.3-Flash"), models.NormalizeName("glm 5.3 flash"))
	}
	if got := models.MatchName("DeepSeek V4.1 Flash (Off-Peak)"); got != "deepseek v4 1 flash" {
		t.Fatalf("MatchName = %q, want %q", got, "deepseek v4 1 flash")
	}
}

func TestParseOpenCodeAPIPaidOnlyAndMultipliers(t *testing.T) {
	payload := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "deepseek-v4.1-flash",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash 1214",
				"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
				"release_date": "2026-10-01",
				"modalities": { "input": ["text"], "output": ["text"] },
				"capabilities": { "reasoning": { "supported": true } },
				"limit": { "context": 128000, "output": 16384 },
				"cost": {
					"text": {
						"input": { "price": 0.15, "cache": { "read": 0.003 } },
						"output": { "price": 0.6 }
					},
					"multipliers": [
						{
							"when": {
								"utc_days": { "in": ["mon", "tue", "wed", "thu", "fri"] },
								"any": [
									{ "all": [{ "utc_hours": { "gte": "01:00" } }, { "utc_hours": { "lt": "04:00" } }] },
									{ "all": [{ "utc_hours": { "gte": "06:00" } }, { "utc_hours": { "lt": "10:00" } }] }
								]
							},
							"factor": 2
						}
					]
				},
				"go": { "monthly_usage": { "go": 100, "go-plus": 400 } }
			},
			{
				"id": "glm-5.3",
				"type": "chat",
				"name": "GLM-5.3",
				"canonical_id": "zhipuai/glm-5.3",
				"release_date": "2026-10-15",
				"modalities": { "input": ["text", "image/jpeg"], "output": ["text"] },
				"capabilities": { "reasoning": { "supported": true } },
				"limit": { "context": 200000, "output": 32768 },
				"cost": {
					"text": {
						"input": { "price": 0.5, "cache": { "read": 0.05, "write": 0.1 } },
						"output": { "price": 2.0 }
					}
				},
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "iceman-contributor-free",
				"type": "chat",
				"name": "Iceman Contributor Free",
				"canonical_id": "iceman/iceman-contributor-free",
				"cost": {
					"text": {
						"input": { "price": 0 },
						"output": { "price": 0 }
					}
				},
				"go": null
			},
			{
				"id": "gemini-decision-1",
				"type": "chat",
				"type": "decision",
				"name": "Gemini Decision 1",
				"cost": { "text": { "input": { "price": 0.1 }, "output": { "price": 0.2 } } },
				"go": { "monthly_usage": { "go": 10 } }
			},
			{
				"id": "zero-limit-model",
				"type": "chat",
				"name": "Zero Limit Model",
				"cost": { "text": { "input": { "price": 0.1 }, "output": { "price": 0.2 } } },
				"go": { "monthly_usage": { "go": 0 } }
			}
		]
	}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI unexpected error: %v", err)
	}

	if len(res.Models) != 2 {
		t.Fatalf("len(Models) = %d, want 2 (non-chat and unpaid/free models must be excluded)", len(res.Models))
	}

	var deepseek *models.AIModel
	var glm *models.AIModel
	for i := range res.Models {
		switch res.Models[i].ID {
		case "deepseek-v4.1-flash-1214":
			deepseek = &res.Models[i]
		case "glm-5.3":
			glm = &res.Models[i]
		}
	}
	if deepseek == nil {
		t.Fatal("missing deepseek-v4.1-flash-1214 with bare lowercase ID")
	}
	if !deepseek.SupportsText || deepseek.SupportsVision || !deepseek.SupportsReasoning {
		t.Fatalf("unexpected deepseek capabilities: text=%v vision=%v reasoning=%v", deepseek.SupportsText, deepseek.SupportsVision, deepseek.SupportsReasoning)
	}
	if deepseek.ContextWindow == nil || *deepseek.ContextWindow != 128000 {
		t.Fatalf("deepseek.ContextWindow = %v, want 128000", deepseek.ContextWindow)
	}
	if deepseek.OutputLimit == nil || *deepseek.OutputLimit != 16384 {
		t.Fatalf("deepseek.OutputLimit = %v, want 16384", deepseek.OutputLimit)
	}
	if deepseek.ReleaseDate == nil || *deepseek.ReleaseDate != "2026-10-01" {
		t.Fatalf("deepseek.ReleaseDate = %v, want 2026-10-01", deepseek.ReleaseDate)
	}

	if glm == nil {
		t.Fatal("missing glm-5.3")
	}
	if !glm.SupportsVision {
		t.Fatal("expected glm.SupportsVision == true")
	}

	if res.MonthlyLimits["deepseek-v4.1-flash-1214"]["oc-go"] != 100 ||
		res.MonthlyLimits["deepseek-v4.1-flash-1214"]["oc-go-plus"] != 400 ||
		res.MonthlyLimits["glm-5.3"]["oc-go"] != 60 ||
		len(res.MonthlyLimits["glm-5.3"]) != 1 {
		t.Fatalf("unexpected MonthlyLimits: %+v", res.MonthlyLimits)
	}

	var dsStandard, dsPeak, glmStandard *models.ModelPricing
	for i := range res.Pricing {
		p := &res.Pricing[i]
		if p.ProviderID != "opencode" {
			t.Fatalf("unexpected ProviderID %q, want opencode", p.ProviderID)
		}
		if p.ModelID == "deepseek-v4.1-flash-1214" && p.Tier == "standard" {
			dsStandard = p
		} else if p.ModelID == "deepseek-v4.1-flash-1214" && p.Tier == "peak" {
			dsPeak = p
		} else if p.ModelID == "glm-5.3" && p.Tier == "standard" {
			glmStandard = p
		}
	}

	if dsStandard == nil {
		t.Fatal("missing deepseek standard pricing row")
	}
	if dsStandard.Input != 0.15 || dsStandard.Output != 0.6 || dsStandard.CacheRead != 0.003 || dsStandard.CacheWrite != nil || dsStandard.PeakSchedule != nil {
		t.Fatalf("unexpected dsStandard: %+v", *dsStandard)
	}

	if dsPeak == nil {
		t.Fatal("missing deepseek peak pricing row")
	}
	if dsPeak.Input != 0.30 || dsPeak.Output != 1.2 || dsPeak.CacheRead != 0.006 || dsPeak.CacheWrite != nil {
		t.Fatalf("unexpected dsPeak rates: %+v", *dsPeak)
	}
	if dsPeak.PeakSchedule == nil || *dsPeak.PeakSchedule != "Mon-Fri 01:00-04:00, 06:00-10:00 UTC" {
		t.Fatalf("dsPeak.PeakSchedule = %v, want %q", dsPeak.PeakSchedule, "Mon-Fri 01:00-04:00, 06:00-10:00 UTC")
	}
	if dsPeak.PeakWindows == nil ||
		!reflect.DeepEqual(dsPeak.PeakWindows.V, []models.PricingWindow{
			{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
			{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
		}) {
		t.Fatalf("deepseek peak windows = %+v", dsPeak.PeakWindows)
	}
	if dsStandard.PeakWindows != nil {
		t.Fatal("standard (off-peak) row must not carry peak windows")
	}

	if glmStandard == nil || glmStandard.CacheWrite == nil || *glmStandard.CacheWrite != 0.1 {
		t.Fatalf("expected glmStandard with CacheWrite=0.1, got %+v", glmStandard)
	}
}

func TestParseOpenCodeAPIIgnoresDegenerateMultipliers(t *testing.T) {
	payload := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "model-degenerate",
				"type": "chat",
				"name": "Model Degenerate",
				"cost": {
					"text": {
						"input": { "price": 0.2, "cache": { "read": 0.02, "write": 0.04 } },
						"output": { "price": 0.8 }
					},
					"multipliers": [
						{
							"when": {
								"utc_days": { "in": ["mon", "tue"] },
								"any": [{ "all": [{ "utc_hours": { "gte": "01:00" } }, { "utc_hours": { "lt": "04:00" } }] }]
							},
							"factor": 0
						},
						{
							"when": {
								"utc_days": { "in": ["mon", "tue"] },
								"any": [{ "all": [{ "utc_hours": { "gte": "01:00" } }, { "utc_hours": { "lt": "04:00" } }] }]
							},
							"factor": -1
						},
						{
							"when": {
								"utc_days": { "in": ["mon", "tue"] },
								"any": [{ "all": [{ "utc_hours": { "gte": "01:00" } }, { "utc_hours": { "lt": "04:00" } }] }]
							},
							"factor": 1
						},
						{
							"when": {},
							"factor": 2
						}
					]
				},
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "model-offpeak",
				"type": "chat",
				"name": "Model OffPeak",
				"cost": {
					"text": {
						"input": { "price": 0.4, "cache": { "read": 0.04, "write": 0.08 } },
						"output": { "price": 1.6 }
					},
					"multipliers": [
						{
							"when": {
								"utc_days": { "in": ["sat", "sun"] },
								"any": [{ "all": [{ "utc_hours": { "gte": "00:00" } }, { "utc_hours": { "lt": "08:00" } }] }]
							},
							"factor": 0.5
						}
					]
				},
				"go": { "monthly_usage": { "go": 60 } }
			}
		]
	}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI error: %v", err)
	}

	var degenerateCount int
	var offPeakRow *models.ModelPricing
	for i := range res.Pricing {
		p := &res.Pricing[i]
		if p.ModelID == "model-degenerate" {
			degenerateCount++
			if p.Tier != "standard" {
				t.Fatalf("degenerate multiplier emitted unexpected tier %q", p.Tier)
			}
		}
		if p.ModelID == "model-offpeak" && p.Tier == "off_peak" {
			offPeakRow = p
		}
	}
	if degenerateCount != 1 {
		t.Fatalf("expected exactly 1 pricing row for model-degenerate, got %d", degenerateCount)
	}
	if offPeakRow == nil {
		t.Fatal("expected off_peak row for model-offpeak")
	}
	if offPeakRow.Input != 0.2 || offPeakRow.Output != 0.8 || offPeakRow.CacheRead != 0.02 || offPeakRow.CacheWrite == nil || *offPeakRow.CacheWrite != 0.04 {
		t.Fatalf("unexpected offPeakRow rates: %+v", *offPeakRow)
	}
	if offPeakRow.PeakSchedule == nil || *offPeakRow.PeakSchedule != "Sat, Sun 00:00-08:00 UTC" {
		t.Fatalf("offPeakRow.PeakSchedule = %v, want %q", offPeakRow.PeakSchedule, "Sat, Sun 00:00-08:00 UTC")
	}

	if _, err := opencode.ParseOpenCodeAPI([]byte(`{bad json`)); err == nil {
		t.Fatal("expected error for invalid JSON payload")
	}
}

func TestParseOpenCodeAPINormalizesReleaseDate(t *testing.T) {
	payload := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "iso-timestamp-model",
				"type": "chat",
				"name": "ISO Timestamp Model",
				"release_date": "2026-10-01T00:00:00Z",
				"cost": { "text": { "input": { "price": 0.2 }, "output": { "price": 0.8 } } },
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "invalid-date-model",
				"type": "chat",
				"name": "Invalid Date Model",
				"release_date": "TBD-soon-maybe",
				"cost": { "text": { "input": { "price": 0.2 }, "output": { "price": 0.8 } } },
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "short-date-model",
				"type": "chat",
				"name": "Short Date Model",
				"release_date": "2026-10",
				"cost": { "text": { "input": { "price": 0.2 }, "output": { "price": 0.8 } } },
				"go": { "monthly_usage": { "go": 60 } }
			}
		]
	}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI error: %v", err)
	}
	if len(res.Models) != 3 {
		t.Fatalf("len(Models) = %d, want 3", len(res.Models))
	}

	got := make(map[string]*string, len(res.Models))
	for _, m := range res.Models {
		got[m.ID] = m.ReleaseDate
	}
	if got["iso-timestamp-model"] == nil || *got["iso-timestamp-model"] != "2026-10-01" {
		t.Fatalf("iso-timestamp-model ReleaseDate = %v, want %q", got["iso-timestamp-model"], "2026-10-01")
	}
	if got["invalid-date-model"] != nil {
		t.Fatalf("invalid-date-model ReleaseDate = %q, want nil", *got["invalid-date-model"])
	}
	if got["short-date-model"] != nil {
		t.Fatalf("short-date-model ReleaseDate = %q, want nil", *got["short-date-model"])
	}
}

func TestParseOpenCodeAPICacheWriteObjectMap(t *testing.T) {
	payload := []byte(`{
		"data": [
			{
				"id": "gpt-5.6-luna",
				"type": "chat",
				"name": "GPT-5.6 Luna",
				"cost": {
					"text": {
						"input": { "price": 0.2, "cache": { "read": 0.02, "write": { "30m": 0.25, "12h": 0.5 } } },
						"output": { "price": 1.2 }
					}
				},
				"go": { "monthly_usage": { "go": 15 } }
			},
			{
				"id": "qwen4-max",
				"type": "chat",
				"name": "Qwen4 Max",
				"cost": {
					"text": {
						"input": { "price": 1.5, "cache": { "read": 0.075, "write": { "1h": 3, "5m": 1.875 } } },
						"output": { "price": 4.5 }
					}
				},
				"go": { "monthly_usage": { "go": 15 } }
			},
			{
				"id": "custom-ttl",
				"type": "chat",
				"name": "Custom TTL",
				"cost": {
					"text": {
						"input": { "price": 1.0, "cache": { "read": 0.1, "write": { "24h": 2.0, "2h": 1.4 } } },
						"output": { "price": 3.0 }
					}
				},
				"go": { "monthly_usage": { "go": 10 } }
			}
		]
	}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI unexpected error: %v", err)
	}
	if len(res.Pricing) != 3 {
		t.Fatalf("len(Pricing) = %d, want 3", len(res.Pricing))
	}
	got := make(map[string]float64)
	for _, p := range res.Pricing {
		if p.CacheWrite != nil {
			got[p.ModelID] = *p.CacheWrite
		}
	}
	if got["gpt-5.6-luna"] != 0.25 {
		t.Fatalf("gpt-5.6-luna cache_write = %v, want 0.25", got["gpt-5.6-luna"])
	}
	if got["qwen4-max"] != 1.875 {
		t.Fatalf("qwen4-max cache_write = %v, want 1.875", got["qwen4-max"])
	}
	if got["custom-ttl"] != 1.4 {
		t.Fatalf("custom-ttl cache_write = %v, want 1.4", got["custom-ttl"])
	}
}

func TestParseOpenCodeAPIModelIdentity(t *testing.T) {
	payload := []byte(`{"object":"list","data":[
		{"id":"gpt-6-luna-decision","canonical_id":"openai/gpt-6-luna","type":"chat","name":"GPT-6 Luna Decision","go":{"monthly_usage":{"go":111}}},
		{"id":"deepseek-v4.1-flash","canonical_id":"deepseek/deepseek-v4.1-flash-1017","type":"chat","name":"DeepSeek V4.1 Flash 1214","go":{"monthly_usage":{"go":100,"go-plus":200}}},
		{"id":"muse-spark-1.2-contributor","canonical_id":"meta/muse-spark-1.2","type":"chat","name":"Muse Spark 1.2 Contributor","go":{"monthly_usage":{"go":30}}},
		{"id":"gpt-6-luna","canonical_id":"openai/gpt-6-luna","type":"chat","name":"GPT-6 Luna","go":{"monthly_usage":{"go":222}}},
		{"id":"jev-1.14","canonical_id":"typesafe/jev-1.14.0","type":"chat","name":"Jev 1.14","go":{"monthly_usage":{"go":50}}},
		{"id":"jev-1.14.0","canonical_id":"typesafe/jev-1.14.0","type":"chat","name":"Jev 1.14.0","go":{"monthly_usage":{"go":75}}},
		{"id":"plain-model","type":"chat","name":"Plain Model","go":{"monthly_usage":{"go":10}}}
	]}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI: %v", err)
	}

	if len(res.Models) != 6 {
		t.Fatalf("len(Models) = %d, want 6: %+v", len(res.Models), res.Models)
	}
	ids := map[string]bool{}
	for _, m := range res.Models {
		ids[m.ID] = true
	}
	for _, want := range []string{"deepseek-v4.1-flash-1214", "muse-spark-1.2", "gpt-6-luna-decision", "gpt-6-luna", "jev-1.14.0", "plain-model"} {
		if !ids[want] {
			t.Fatalf("missing model %q in %v", want, ids)
		}
	}
	for _, notWant := range []string{"deepseek-v4.1-flash", "muse-spark-1.2-contributor", "jev-1.14"} {
		if ids[notWant] {
			t.Fatalf("unexpected model %q present (id alias not applied)", notWant)
		}
	}
	if got := res.MonthlyLimits["gpt-6-luna"]["oc-go"]; got != 222 {
		t.Fatalf("gpt-6-luna oc-go limit = %v, want 222", got)
	}
	if got := res.MonthlyLimits["gpt-6-luna-decision"]["oc-go"]; got != 111 {
		t.Fatalf("gpt-6-luna-decision oc-go limit = %v, want 111 (distinct id stays distinct)", got)
	}
	if got := res.MonthlyLimits["deepseek-v4.1-flash-1214"]["oc-go"]; got != 100 {
		t.Fatalf("deepseek-v4.1-flash-1214 oc-go limit = %v, want 100", got)
	}
	if got := res.MonthlyLimits["muse-spark-1.2"]["oc-go"]; got != 30 {
		t.Fatalf("muse-spark-1.2 oc-go limit = %v, want 30", got)
	}
	if got := res.MonthlyLimits["jev-1.14.0"]["oc-go"]; got != 75 {
		t.Fatalf("jev-1.14.0 oc-go limit = %v, want 75 (exact-id base item wins over alias)", got)
	}
}

func TestParseOpenCodeAPIBaseRatesAndGoRequests(t *testing.T) {
	payload := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "deepseek-v4.1-flash",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash 1214",
				"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
				"cost": {
					"text": {
						"input": { "price": 0.15, "cache": { "read": 0.003 } },
						"output": { "price": 0.6 }
					}
				},
				"go": { "monthly_usage": { "go": 100, "go-plus": 200 }, "requests": 5000 }
			},
			{
				"id": "plain-model",
				"type": "chat",
				"name": "Plain Model",
				"cost": {
					"text": {
						"input": { "price": 1 },
						"output": { "price": 2 }
					}
				},
				"go": { "monthly_usage": { "go": 10 } }
			}
		]
	}`)
	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI err: %v", err)
	}
	if len(res.Models) != 2 {
		t.Fatalf("len(Models) = %d, want 2: %+v", len(res.Models), res.Models)
	}
	ds := res.BaseRates["deepseek-v4.1-flash-1214"]
	if ds.APIID != "deepseek-v4.1-flash" || ds.Input != 0.15 || ds.Output != 0.6 {
		t.Fatalf("deepseek base rates = %+v, want APIID deepseek-v4.1-flash with 0.15/0.6", ds)
	}
	if ds.CacheRead == nil || *ds.CacheRead != 0.003 {
		t.Fatalf("deepseek CacheRead = %v, want 0.003", ds.CacheRead)
	}
	if got := res.GoRequests["deepseek-v4.1-flash-1214"]; got != 5000 {
		t.Fatalf("deepseek GoRequests = %v, want 5000", got)
	}
	plain := res.BaseRates["plain-model"]
	if plain.APIID != "plain-model" || plain.Input != 1 || plain.Output != 2 {
		t.Fatalf("plain base rates = %+v, want APIID plain-model with 1/2", plain)
	}
	if plain.CacheRead != nil {
		t.Fatalf("plain CacheRead = %v, want nil (API omits cache.read)", *plain.CacheRead)
	}
	if _, ok := res.GoRequests["plain-model"]; ok {
		t.Fatalf("plain-model should have no GoRequests entry")
	}
	for _, pr := range res.Pricing {
		if pr.ModelID == "plain-model" && pr.Tier == models.TierStandard && pr.CacheRead != 0 {
			t.Fatalf("plain standard pricing CacheRead = %v, want 0", pr.CacheRead)
		}
	}
}

func TestParseOpenCodeAPIKeepsFastVariant(t *testing.T) {
	base := `{
		"id": "deepseek-v4.1-flash",
		"type": "chat",
		"name": "DeepSeek V4.1 Flash 1214",
		"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
		"cost": {
			"text": {
				"input": { "price": 0.15, "cache": { "read": 0.003 } },
				"output": { "price": 0.6 }
			}
		},
		"go": { "monthly_usage": { "go": 100, "go-plus": 200 } }
	}`
	fast := `{
		"id": "deepseek-v4.1-flash-fast",
		"type": "chat",
		"name": "DeepSeek V4.1 Flash 1214 Fast",
		"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
		"cost": {
			"text": {
				"input": { "price": 0.3, "cache": { "read": 0.006 } },
				"output": { "price": 1.2 }
			},
			"multipliers": [
				{
					"when": {
						"utc_days": { "in": ["mon", "tue", "wed", "thu", "fri"] },
						"any": [
							{ "all": [{ "utc_hours": { "gte": "01:00" } }, { "utc_hours": { "lt": "04:00" } }] },
							{ "all": [{ "utc_hours": { "gte": "06:00" } }, { "utc_hours": { "lt": "10:00" } }] }
						]
					},
					"factor": 2
				}
			]
		},
		"go": { "monthly_usage": { "go": 20, "go-plus": 80 } }
	}`

	for _, tc := range []struct {
		name    string
		payload string
	}{
		{name: "base first", payload: `{"object":"list","data":[` + base + `,` + fast + `]}`},
		{name: "fast first", payload: `{"object":"list","data":[` + fast + `,` + base + `]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := opencode.ParseOpenCodeAPI([]byte(tc.payload))
			if err != nil {
				t.Fatalf("ParseOpenCodeAPI error: %v", err)
			}
			names := make(map[string]string, len(res.Models))
			for _, m := range res.Models {
				names[m.ID] = m.Name
			}
			if len(res.Models) != 2 ||
				names["deepseek-v4.1-flash-1214"] != "DeepSeek V4.1 Flash 1214" ||
				names["deepseek-v4.1-flash-fast"] != "DeepSeek V4.1 Flash 1214 Fast" {
				t.Fatalf("models = %+v, want canonical base and fast variant", names)
			}
			if got := res.MonthlyLimits["deepseek-v4.1-flash-1214"]["oc-go"]; got != 100 {
				t.Fatalf("base oc-go limit = %v, want 100", got)
			}
			if got := res.MonthlyLimits["deepseek-v4.1-flash-fast"]; got["oc-go"] != 20 || got["oc-go-plus"] != 80 {
				t.Fatalf("fast limits = %+v, want oc-go 20 and oc-go-plus 80", got)
			}
			if rates := res.BaseRates["deepseek-v4.1-flash-fast"]; rates.APIID != "deepseek-v4.1-flash-fast" || rates.Input != 0.3 || rates.Output != 1.2 {
				t.Fatalf("fast base rates = %+v, want APIID deepseek-v4.1-flash-fast with 0.3/1.2", rates)
			}

			var std, peak *models.ModelPricing
			for i := range res.Pricing {
				p := &res.Pricing[i]
				if p.ModelID != "deepseek-v4.1-flash-fast" {
					continue
				}
				switch p.Tier {
				case models.TierStandard:
					std = p
				case models.TierPeak:
					peak = p
				}
			}
			if std == nil || std.Input != 0.3 || std.Output != 1.2 || std.CacheRead != 0.006 {
				t.Fatalf("fast standard pricing = %+v, want 0.3/1.2/0.006", std)
			}
			if peak == nil || peak.Input != 0.6 || peak.Output != 2.4 || peak.CacheRead != 0.012 || peak.PeakWindows == nil {
				t.Fatalf("fast peak pricing = %+v, want 0.6/2.4/0.012 with peak windows", peak)
			}
		})
	}
}
