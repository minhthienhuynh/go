package opencode_test

import (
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
				"name": "DeepSeek V4.1 Flash",
				"canonical_id": "deepseek/deepseek-v4.1-flash",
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
		case "deepseek-v4.1-flash":
			deepseek = &res.Models[i]
		case "glm-5.3":
			glm = &res.Models[i]
		}
	}
	if deepseek == nil {
		t.Fatal("missing deepseek-v4.1-flash with bare lowercase ID")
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

	if res.MonthlyLimits["deepseek-v4.1-flash"]["oc-go"] != 100 ||
		res.MonthlyLimits["deepseek-v4.1-flash"]["oc-go-plus"] != 400 ||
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
		if p.ModelID == "deepseek-v4.1-flash" && p.Tier == "standard" {
			dsStandard = p
		} else if p.ModelID == "deepseek-v4.1-flash" && p.Tier == "peak" {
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

func TestParseOpenCodeConsoleHTML(t *testing.T) {
	t.Run("modern console table with badges and scaling", func(t *testing.T) {
		modernHTML := `
			<table>
				<thead>
					<tr><th>Model</th><th>Bars</th><th>Est. requests / 5 hr</th><th>Monthly limit</th></tr>
				</thead>
				<tbody>
					<tr>
						<th scope="row"><span>Kimi K3</span></th>
						<td></td>
						<td data-allowance-type="requests">
							<span data-plan="go"><span data-layer="current-value">98</span></span>
							<span data-plan="go-plus"><span data-layer="current-value">392</span></span>
						</td>
						<td data-allowance-type="usage">
							<span data-plan="go"><span data-layer="current-value">$15</span></span>
						</td>
					</tr>
					<tr>
						<th scope="row"><span>Qwen4 MaxNew</span></th>
						<td></td>
						<td data-allowance-type="requests">
							<span data-plan="go"><span data-layer="current-value">463</span></span>
						</td>
						<td data-allowance-type="usage"></td>
					</tr>
					<tr>
						<th scope="row"><span>GLM-5.3 Limited access</span></th>
						<td></td>
						<td data-allowance-type="requests">
							<span data-plan="go">1,200</span>
						</td>
						<td data-allowance-type="usage"></td>
					</tr>
				</tbody>
			</table>
		`
		rows := opencode.ParseOpenCodeConsoleHTML(modernHTML)
		if len(rows) != 3 {
			t.Fatalf("len(rows) = %d, want 3: %+v", len(rows), rows)
		}

		r0Go := rows[0].ByPlan["oc-go"]
		r0Plus := rows[0].ByPlan["oc-go-plus"]
		if rows[0].Name != "Kimi K3" ||
			*r0Go.Per5h != 98 || *r0Go.PerWeek != 245 || *r0Go.PerMonth != 490 ||
			*r0Plus.Per5h != 392 || *r0Plus.PerWeek != 980 || *r0Plus.PerMonth != 1960 {
			t.Fatalf("unexpected row[0]: %+v", rows[0])
		}
		r1Go := rows[1].ByPlan["oc-go"]
		if rows[1].Name != "Qwen4 Max" || *r1Go.Per5h != 463 || *r1Go.PerWeek != 1160 || *r1Go.PerMonth != 2320 {
			t.Fatalf("unexpected row[1]: %+v", rows[1])
		}
		r2Go := rows[2].ByPlan["oc-go"]
		if rows[2].Name != "GLM-5.3" || *r2Go.Per5h != 1200 || *r2Go.PerWeek != 3000 || *r2Go.PerMonth != 6000 {
			t.Fatalf("unexpected row[2]: %+v", rows[2])
		}
	})

	t.Run("preserves new in start or middle while stripping trailing badges", func(t *testing.T) {
		html := `
			<table>
				<thead>
					<tr><th>Model</th><th>Est. requests / 5 hr</th></tr>
				</thead>
				<tbody>
					<tr>
						<th scope="row"><span>New Horizon</span></th>
						<td data-allowance-type="requests"><span data-plan="go">100</span></td>
					</tr>
					<tr>
						<th scope="row"><span>Qwen3 Renew</span></th>
						<td data-allowance-type="requests"><span data-plan="go">200</span></td>
					</tr>
					<tr>
						<th scope="row"><span>Qwen3 Renew New</span></th>
						<td data-allowance-type="requests"><span data-plan="go">300</span></td>
					</tr>
					<tr>
						<th scope="row"><span>Qwen3 Unlimited</span></th>
						<td data-allowance-type="requests"><span data-plan="go">400</span></td>
					</tr>
					<tr>
						<th scope="row"><span>Alpha Limited preview</span></th>
						<td data-allowance-type="requests"><span data-plan="go">500</span></td>
					</tr>
				</tbody>
			</table>
		`
		rows := opencode.ParseOpenCodeConsoleHTML(html)
		wantNames := []string{"New Horizon", "Qwen3 Renew", "Qwen3 Renew", "Qwen3 Unlimited", "Alpha"}
		if len(rows) != len(wantNames) {
			t.Fatalf("len(rows) = %d, want %d: %+v", len(rows), len(wantNames), rows)
		}
		for i, want := range wantNames {
			if rows[i].Name != want {
				t.Fatalf("rows[%d].Name = %q, want %q", i, rows[i].Name, want)
			}
		}
	})

	t.Run("empty and malformed HTML returns empty slice", func(t *testing.T) {
		if rows := opencode.ParseOpenCodeConsoleHTML(""); len(rows) != 0 {
			t.Fatalf("expected empty slice for empty HTML, got %+v", rows)
		}
		if rows := opencode.ParseOpenCodeConsoleHTML("<div><table><tr><td>broken"); len(rows) != 0 {
			t.Fatalf("expected empty slice for malformed HTML, got %+v", rows)
		}
	})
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

func TestParseOpenCodeAPICanonicalIdentity(t *testing.T) {
	payload := []byte(`{"object":"list","data":[
		{"id":"gpt-6-luna-decision","canonical_id":"openai/gpt-6-luna","type":"chat","name":"GPT-6 Luna Decision","go":{"monthly_usage":{"go":111}}},
		{"id":"deepseek-v4.1-flash","canonical_id":"deepseek/deepseek-v4.1-flash-1017","type":"chat","name":"DeepSeek V4.1 Flash 1017","go":{"monthly_usage":{"go":100,"go-plus":200}}},
		{"id":"gpt-6-luna","canonical_id":"openai/gpt-6-luna","type":"chat","name":"GPT-6 Luna","go":{"monthly_usage":{"go":222}}},
		{"id":"jev-1.14","canonical_id":"typesafe/jev-1.14.0","type":"chat","name":"Jev 1.14","go":{"monthly_usage":{"go":50}}},
		{"id":"plain-model","type":"chat","name":"Plain Model","go":{"monthly_usage":{"go":10}}}
	]}`)

	res, err := opencode.ParseOpenCodeAPI(payload)
	if err != nil {
		t.Fatalf("ParseOpenCodeAPI: %v", err)
	}

	ids := map[string]bool{}
	for _, m := range res.Models {
		ids[m.ID] = true
	}
	for _, want := range []string{"deepseek-v4.1-flash-1017", "gpt-6-luna", "jev-1.14.0", "plain-model"} {
		if !ids[want] {
			t.Fatalf("missing model %q in %v", want, ids)
		}
	}
	for _, notWant := range []string{"deepseek-v4.1-flash", "gpt-6-luna-decision", "jev-1.14"} {
		if ids[notWant] {
			t.Fatalf("unexpected model %q present (canonical identity not applied)", notWant)
		}
	}
	if got := res.MonthlyLimits["gpt-6-luna"]["oc-go"]; got != 222 {
		t.Fatalf("gpt-6-luna oc-go limit = %v, want 222 (exact-id base item wins over decision variant)", got)
	}
	if got := res.MonthlyLimits["deepseek-v4.1-flash-1017"]["oc-go"]; got != 100 {
		t.Fatalf("deepseek-v4.1-flash-1017 oc-go limit = %v, want 100", got)
	}
}
