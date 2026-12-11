package opencode

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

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

func TestOpenCodeSourceFetchSemantics(t *testing.T) {
	apiBody := `{"object":"list","data":[{"id":"glm-5.3","type":"chat","name":"GLM-5.3","canonical_id":"zhipuai/glm-5.3","limit":{"context":200000,"output":32768},"cost":{"text":{"input":{"price":0.5,"cache":{"read":0.05}},"output":{"price":2.0}}},"go":{"monthly_usage":{"go":60,"go-plus":240}}}]}`
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	t.Run("succeeds with api and console bodies", func(t *testing.T) {
		src := New(testutil.FakeFetcher{Bodies: map[string][]byte{
			crawl.OpenCodeAPIURL:     []byte(apiBody),
			crawl.OpenCodeConsoleURL: []byte(`<table><thead><tr><th>Model</th><th>Est. requests / 5 hr</th></tr></thead><tbody><tr><th scope="row"><span>GLM-5.3</span></th><td data-allowance-type="requests"><span data-plan="go">1,200</span><span data-plan="go-plus">4,800</span></td></tr></tbody></table>`),
		}})
		data, err := src.Build(context.Background(), now)
		if err != nil {
			t.Fatalf("Build unexpected error: %v", err)
		}
		if len(data.Models) != 1 {
			t.Fatalf("models = %d, want 1", len(data.Models))
		}
	})

	t.Run("api failure propagates", func(t *testing.T) {
		src := New(testutil.FakeFetcher{Errs: map[string]error{crawl.OpenCodeAPIURL: errors.New("api down")}})
		if _, err := src.Build(context.Background(), now); err == nil {
			t.Fatal("expected error when OpenCode API fetch fails")
		}
	})

	t.Run("console failure yields empty result from builder", func(t *testing.T) {
		src := New(testutil.FakeFetcher{
			Bodies: map[string][]byte{crawl.OpenCodeAPIURL: []byte(apiBody)},
			Errs:   map[string]error{crawl.OpenCodeConsoleURL: errors.New("console down")},
		})
		if _, err := src.Build(context.Background(), now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("Build with console failure err = %v, want ErrEmptyCrawlResult (console rows are required by the builder)", err)
		}
	})
}

func TestBuildOpenCodeProviderDataJoinAndEdgeCases(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC)

	apiJSON := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "deepseek-v4.1-flash",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash",
				"canonical_id": "deepseek/deepseek-v4.1-flash",
				"release_date": "2026-10-01",
				"modalities": { "input": ["text"] },
				"capabilities": { "reasoning": { "supported": true } },
				"limit": { "context": 128000, "output": 16384 },
				"cost": {
					"text": {
						"input": { "price": 0.15, "cache": { "read": 0.003 } },
						"output": { "price": 0.6 }
					}
				},
				"go": { "monthly_usage": { "go": 100, "go-plus": 200 } }
			},
			{
				"id": "glm-5.3",
				"type": "chat",
				"name": "GLM-5.3",
				"canonical_id": "zhipuai/glm-5.3",
				"limit": { "context": 200000, "output": 32768 },
				"cost": {
					"text": {
						"input": { "price": 0.5, "cache": { "read": 0.05 } },
						"output": { "price": 2.0 }
					}
				},
				"go": { "monthly_usage": { "go": 60, "go-plus": 240 } }
			},
			{
				"id": "partial-zero-model",
				"type": "chat",
				"name": "Partial Zero Model",
				"canonical_id": "moonshotai/partial-zero",
				"cost": {
					"text": {
						"input": { "price": 0.5, "cache": { "read": 0.05 } },
						"output": { "price": 2.0 }
					}
				},
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "unlisted-embedding-model",
				"type": "embedding",
				"name": "Unlisted Embedding Model",
				"canonical_id": "openai/text-embedding-3-small",
				"cost": { "text": { "input": { "price": 0.02 }, "output": { "price": 0 } } },
				"go": { "monthly_usage": { "go": 10 } }
			},
			{
				"id": "free-promo-model",
				"type": "chat",
				"name": "Free Promo Model",
				"canonical_id": "iceman/free-promo",
				"cost": {
					"text": {
						"input": { "price": 0 },
						"output": { "price": 0 }
					}
				},
				"go": null
			}
		]
	}`)

	// Notice:
	// - DeepSeek V4.1 Flash (Off-Peak) joins DeepSeek V4.1 Flash via MatchName!
	// - GLM-5.3 has Console row + AA & models.dev enrichment.
	// - Partial Zero Model has 0 requests -> must clear EstPer5h/EstPerWeek/EstPerMonth to nil.
	// - Unlisted Embedding Model is absent from Console -> must be omitted from models, pricing, and estimates.
	// - Unknown Phantom Model has no API match -> must be ignored.
	// - Free Promo Model is unpaid in API -> must be ignored even if present in Console.
	consoleHTML := `
	<table>
		<thead><tr><th>Model</th><th>Est. requests / 5 hr</th></tr></thead>
		<tbody>
			<tr><th scope="row"><span>DeepSeek V4.1 Flash (Off-Peak)</span></th><td data-allowance-type="requests"><span data-plan="go">50,000</span><span data-plan="go-plus">100,000</span></td></tr>
			<tr><th scope="row"><span>GLM-5.3</span></th><td data-allowance-type="requests"><span data-plan="go">1,200</span><span data-plan="go-plus">4,800</span></td></tr>
			<tr><th scope="row"><span>Partial Zero Model</span></th><td data-allowance-type="requests"><span data-plan="go">0</span></td></tr>
			<tr><th scope="row"><span>Unknown Phantom Model</span></th><td data-allowance-type="requests"><span data-plan="go">999</span></td></tr>
			<tr><th scope="row"><span>Free Promo Model</span></th><td data-allowance-type="requests"><span data-plan="go">1,000</span></td></tr>
		</tbody>
	</table>`

	const q = `\"`
	aaHTML := `<script>[{` + q + `initialModels` + q + `:[` +
		`{` + q + `slug` + q + `:` + q + `deepseek-v4-1-flash-1017` + q + `,` + q + `name` + q + `:` + q + `DeepSeek V4.1 Flash 1017 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:32.6,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `glm-5-3` + q + `,` + q + `name` + q + `:` + q + `GLM-5.3 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:31.7,` + q + `intelligenceIndexIsEstimated` + q + `:false}` +
		`]}]</script>`

	// models.dev tries to override deepseek-v4.1-flash (must NOT overwrite 2026-10-01),
	// and fills nil ReleaseDate on glm-5.3.
	modelsDevJSON := []byte(`{
		"prov1": { "models": {
			"deepseek-v4.1-flash": { "name": "DeepSeek V4.1 Flash", "release_date": "1999-01-01" },
			"glm-5.3":             { "name": "GLM-5.3",             "release_date": "2026-10-15" }
		} }
	}`)

	data, err := buildProviderData(apiJSON, consoleHTML, fetchedAt, "")
	if err != nil {
		t.Fatalf("BuildOpenCodeProviderData unexpected error: %v", err)
	}
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.AALeaderboardURL: []byte(aaHTML),
		crawl.ModelsDevURL:     modelsDevJSON,
	}})
	payload := enricher.Enrich(data).DatabasePayload()

	// Providers & Plans
	if len(payload.Providers) != 1 || payload.Providers[0].ID != "opencode" || payload.Providers[0].Name != "OpenCode Go" {
		t.Fatalf("unexpected Providers: %+v", payload.Providers)
	}
	if len(payload.Plans) != 2 || payload.Plans[0].ID != "oc-go" || payload.Plans[1].ID != "oc-go-plus" {
		t.Fatalf("unexpected Plans: %+v", payload.Plans)
	}
	plan := payload.Plans[0]
	if plan.MonthlyPriceUSD != 10 || plan.MonthlyCreditUSD != 60 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 60 {
		t.Fatalf("unexpected oc-go plan fields: %+v", plan)
	}
	if plan.Limit5hUSD == nil || *plan.Limit5hUSD != 12 || plan.LimitWeeklyUSD == nil || *plan.LimitWeeklyUSD != 30 {
		t.Fatalf("unexpected oc-go dollar limits: %+v", plan)
	}
	if plan.Limit5hPercent == nil || *plan.Limit5hPercent != 20 || plan.LimitWeeklyPercent == nil || *plan.LimitWeeklyPercent != 50 || plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("unexpected oc-go percent limits: %+v", plan)
	}
	plusPlan := payload.Plans[1]
	if plusPlan.Name != "OpenCode Go Plus" || plusPlan.MonthlyPriceUSD != 40 || plusPlan.MonthlyCreditUSD != 240 || !plusPlan.HasAPIAccess || plusPlan.LimitMonthlyUSD != 240 {
		t.Fatalf("unexpected oc-go-plus plan fields: %+v", plusPlan)
	}
	if plusPlan.Limit5hUSD == nil || *plusPlan.Limit5hUSD != 48 || plusPlan.LimitWeeklyUSD == nil || *plusPlan.LimitWeeklyUSD != 120 {
		t.Fatalf("unexpected oc-go-plus dollar limits: %+v", plusPlan)
	}

	// Only the 3 Console-listed paid models survive (no unlisted-embedding-model, Unknown Phantom Model, or Free Promo Model)
	if len(payload.Models) != 3 {
		t.Fatalf("len(Models) = %d, want 3: %+v", len(payload.Models), payload.Models)
	}
	if len(payload.Pricing) != 3 {
		t.Fatalf("len(Pricing) = %d, want 3 (unlisted-embedding-model pricing must be pruned): %+v", len(payload.Pricing), payload.Pricing)
	}
	modelsByID := make(map[string]models.AIModel)
	for _, m := range payload.Models {
		modelsByID[m.ID] = m
	}

	dsModel := modelsByID["deepseek-v4.1-flash"]
	if dsModel.IntelligenceIndex == nil || math.Abs(*dsModel.IntelligenceIndex-32.6) > 1e-9 {
		t.Fatalf("deepseek IntelligenceIndex = %v, want 32.64", dsModel.IntelligenceIndex)
	}
	if dsModel.ReleaseDate == nil || *dsModel.ReleaseDate != "2026-10-01" {
		t.Fatalf("deepseek ReleaseDate = %v, want 2026-10-01 (must not be overwritten by models.dev)", dsModel.ReleaseDate)
	}

	glmModel := modelsByID["glm-5.3"]
	if glmModel.IntelligenceIndex == nil || math.Abs(*glmModel.IntelligenceIndex-31.7) > 1e-9 {
		t.Fatalf("glm IntelligenceIndex = %v, want 31.74", glmModel.IntelligenceIndex)
	}
	if glmModel.ReleaseDate == nil || *glmModel.ReleaseDate != "2026-10-15" {
		t.Fatalf("glm ReleaseDate = %v, want 2026-10-15 (filled from models.dev)", glmModel.ReleaseDate)
	}

	// PlanModels checks (oc-go for all 3 models + oc-go-plus for DeepSeek V4.1 Flash and GLM-5.3)
	if len(payload.PlanModels) != 5 {
		t.Fatalf("len(PlanModels) = %d, want 5: %+v", len(payload.PlanModels), payload.PlanModels)
	}
	pmByKey := make(map[string]models.PlanModelEstimate)
	for _, pm := range payload.PlanModels {
		pmByKey[pm.PlanID+":"+pm.ModelID] = pm
		if pm.SourceURL == nil || *pm.SourceURL != "https://opencode.ai/console/go" {
			t.Fatalf("PlanModel %s:%s SourceURL = %v, want https://opencode.ai/console/go", pm.PlanID, pm.ModelID, pm.SourceURL)
		}
		if pm.FetchedAt == nil || !pm.FetchedAt.Equal(fetchedAt) {
			t.Fatalf("PlanModel %s:%s FetchedAt = %v, want %v", pm.PlanID, pm.ModelID, pm.FetchedAt, fetchedAt)
		}
	}

	dsPM := pmByKey["oc-go:deepseek-v4.1-flash"]
	if dsPM.MonthlyCreditsUSD != 100 {
		t.Fatalf("deepseek oc-go MonthlyCreditsUSD = %v, want 100", dsPM.MonthlyCreditsUSD)
	}
	if dsPM.EstPer5h == nil || *dsPM.EstPer5h != 50000 || dsPM.EstPerWeek == nil || *dsPM.EstPerWeek != 125000 || dsPM.EstPerMonth == nil || *dsPM.EstPerMonth != 250000 {
		t.Fatalf("deepseek oc-go Console estimates mismatch: %+v", dsPM)
	}

	dsPlusPM := pmByKey["oc-go-plus:deepseek-v4.1-flash"]
	if dsPlusPM.MonthlyCreditsUSD != 200 {
		t.Fatalf("deepseek oc-go-plus MonthlyCreditsUSD = %v, want 200", dsPlusPM.MonthlyCreditsUSD)
	}
	if dsPlusPM.EstPer5h == nil || *dsPlusPM.EstPer5h != 100000 || dsPlusPM.EstPerWeek == nil || *dsPlusPM.EstPerWeek != 250000 || dsPlusPM.EstPerMonth == nil || *dsPlusPM.EstPerMonth != 500000 {
		t.Fatalf("deepseek oc-go-plus Console estimates mismatch: %+v", dsPlusPM)
	}

	// GLM-5.3 estimates parsed from Console HTML for both oc-go and oc-go-plus
	glmPM := pmByKey["oc-go:glm-5.3"]
	if glmPM.MonthlyCreditsUSD != 60 || glmPM.EstPer5h == nil || *glmPM.EstPer5h != 1200 || glmPM.EstPerWeek == nil || *glmPM.EstPerWeek != 3000 || glmPM.EstPerMonth == nil || *glmPM.EstPerMonth != 6000 {
		t.Fatalf("glm oc-go Console estimates mismatch: %+v", glmPM)
	}
	glmPlusPM := pmByKey["oc-go-plus:glm-5.3"]
	if glmPlusPM.MonthlyCreditsUSD != 240 || glmPlusPM.EstPer5h == nil || *glmPlusPM.EstPer5h != 4800 || glmPlusPM.EstPerWeek == nil || *glmPlusPM.EstPerWeek != 12000 || glmPlusPM.EstPerMonth == nil || *glmPlusPM.EstPerMonth != 24000 {
		t.Fatalf("glm oc-go-plus Console estimates mismatch: %+v", glmPlusPM)
	}

	// Partial / zero Console estimate cleared to nil
	partialPM := pmByKey["oc-go:partial-zero-model"]
	if partialPM.EstPer5h != nil || partialPM.EstPerWeek != nil || partialPM.EstPerMonth != nil {
		t.Fatalf("expected all estimates cleared to nil on zero/partial row, got 5h=%v week=%v month=%v", partialPM.EstPer5h, partialPM.EstPerWeek, partialPM.EstPerMonth)
	}

	t.Run("returns ErrEmptyCrawlResult when API yields 0 paid models", func(t *testing.T) {
		emptyAPI := []byte(`{"object":"list","data":[{"id":"free","type":"chat","name":"Free","go":null}]}`)
		_, err := buildProviderData(emptyAPI, "", fetchedAt, "")
		if !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("err = %v, want errors.Is(_, ErrEmptyCrawlResult)", err)
		}
	})

	t.Run("returns ErrEmptyCrawlResult when Console HTML has no matching rows and honors custom SourceURL", func(t *testing.T) {
		singleAPI := []byte(`{
			"object": "list",
			"data": [
				{
					"id": "paid-no-rates",
					"type": "chat",
					"name": "Paid No Rates",
					"go": { "monthly_usage": { "go": 45 } }
				}
			]
		}`)
		if _, err := buildProviderData(singleAPI, "", fetchedAt, ""); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("err = %v, want errors.Is(_, ErrEmptyCrawlResult)", err)
		}

		res, err := buildProviderData(singleAPI, `<table><tr><th>Model</th><th>Est</th></tr><tr><th><span>Paid No Rates</span></th><td data-allowance-type="requests"><span data-plan="go">400</span></td></tr></table>`, fetchedAt, "https://custom.example/go")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.PlanModels) != 1 {
			t.Fatalf("len(PlanModels) = %d, want 1", len(res.PlanModels))
		}
		pm := res.PlanModels[0]
		if pm.MonthlyCreditsUSD != 45 || pm.EstPer5h == nil || *pm.EstPer5h != 400 || pm.EstPerWeek == nil || *pm.EstPerWeek != 1000 || pm.EstPerMonth == nil || *pm.EstPerMonth != 2000 {
			t.Fatalf("unexpected PlanModel: %+v", pm)
		}
		if pm.SourceURL == nil || *pm.SourceURL != "https://custom.example/go" {
			t.Fatalf("SourceURL = %v, want https://custom.example/go", pm.SourceURL)
		}
	})

	t.Run("returns parse error for invalid OpenCodeAPI JSON", func(t *testing.T) {
		_, err := buildProviderData([]byte(`{broken`), "", fetchedAt, "")
		if err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("expected JSON parse error, got %v", err)
		}
	})
}
