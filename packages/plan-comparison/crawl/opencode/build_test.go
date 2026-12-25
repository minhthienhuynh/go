package opencode

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

type recordingFetcher struct {
	bodies map[string][]byte
	errs   map[string]error
	calls  []string
}

func (f *recordingFetcher) Get(_ context.Context, url string) ([]byte, error) {
	f.calls = append(f.calls, url)
	if err := f.errs[url]; err != nil {
		return nil, err
	}
	return f.bodies[url], nil
}

const glm53APIBody = `{"object":"list","data":[{"id":"glm-5.3","type":"chat","name":"GLM-5.3","canonical_id":"zhipuai/glm-5.3","limit":{"context":200000,"output":32768},"cost":{"text":{"input":{"price":0.5,"cache":{"read":0.05}},"output":{"price":2.0}}},"go":{"monthly_usage":{"go":60,"go-plus":240}}}]}`

func estTriple(t *testing.T, pm models.PlanModelEstimate) (float64, float64, float64) {
	t.Helper()
	if pm.EstPer5h == nil || pm.EstPerWeek == nil || pm.EstPerMonth == nil {
		t.Fatalf("%s:%s estimates = %v/%v/%v, want all non-nil", pm.PlanID, pm.ModelID, pm.EstPer5h, pm.EstPerWeek, pm.EstPerMonth)
	}
	return *pm.EstPer5h, *pm.EstPerWeek, *pm.EstPerMonth
}

func TestOpenCodeSourceFetchesOnlyAPI(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	t.Run("fetches only the inference API", func(t *testing.T) {
		fetcher := &recordingFetcher{bodies: map[string][]byte{crawl.OpenCodeAPIURL: []byte(glm53APIBody)}}
		src := New(fetcher)
		data, err := src.Build(context.Background(), now)
		if err != nil {
			t.Fatalf("Build unexpected error: %v", err)
		}
		if len(data.Models) != 1 {
			t.Fatalf("models = %d, want 1", len(data.Models))
		}
		if len(data.PlanModels) != 2 {
			t.Fatalf("plan models = %d, want 2", len(data.PlanModels))
		}
		if !reflect.DeepEqual(fetcher.calls, []string{crawl.OpenCodeAPIURL}) {
			t.Fatalf("fetch calls = %v, want [%s]", fetcher.calls, crawl.OpenCodeAPIURL)
		}
		byPlan := make(map[string]models.PlanModelEstimate)
		for _, pm := range data.PlanModels {
			byPlan[pm.PlanID] = pm
		}
		if p5, wk, mo := estTriple(t, byPlan["oc-go"]); p5 != 3690 || wk != 9220 || mo != 18400 {
			t.Fatalf("oc-go glm-5.3 = %v/%v/%v, want 3690/9220/18400", p5, wk, mo)
		}
		if p5, wk, mo := estTriple(t, byPlan["oc-go-plus"]); p5 != 14800 || wk != 37000 || mo != 74000 {
			t.Fatalf("oc-go-plus glm-5.3 = %v/%v/%v, want 14800/37000/74000", p5, wk, mo)
		}
	})

	t.Run("api failure propagates", func(t *testing.T) {
		sentinel := errors.New("api down")
		fetcher := &recordingFetcher{errs: map[string]error{crawl.OpenCodeAPIURL: sentinel}}
		src := New(fetcher)
		if _, err := src.Build(context.Background(), now); !errors.Is(err, sentinel) {
			t.Fatalf("Build err = %v, want sentinel api error", err)
		}
		if !reflect.DeepEqual(fetcher.calls, []string{crawl.OpenCodeAPIURL}) {
			t.Fatalf("fetch calls = %v, want [%s]", fetcher.calls, crawl.OpenCodeAPIURL)
		}
	})
}

func TestBuildOpenCodeProviderDataAPIOnly(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC)

	apiJSON := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "deepseek-v4.1-flash",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash 1214",
				"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
				"release_date": "2026-10-01",
				"modalities": { "input": ["text"] },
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
				"id": "partial-only-go",
				"type": "chat",
				"name": "Partial Only Go",
				"cost": {
					"text": {
						"input": { "price": 1.0, "cache": { "read": 0.2 } },
						"output": { "price": 3.2 }
					}
				},
				"go": { "monthly_usage": { "go": 60 } }
			},
			{
				"id": "paid-no-rates",
				"type": "chat",
				"name": "Paid No Rates",
				"go": { "monthly_usage": { "go": 45 } }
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

	const q = `\"`
	aaHTML := `<script>[{` + q + `initialModels` + q + `:[` +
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

	data, err := buildProviderData(apiJSON, fetchedAt, "")
	if err != nil {
		t.Fatalf("buildProviderData unexpected error: %v", err)
	}
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.AALeaderboardURL: []byte(aaHTML),
		crawl.ModelsDevURL:     modelsDevJSON,
	}})
	payload := enricher.Enrich(data).DatabasePayload()

	if len(payload.Providers) != 1 || payload.Providers[0].ID != "opencode" {
		t.Fatalf("unexpected Providers: %+v", payload.Providers)
	}
	if len(payload.Plans) != 2 || payload.Plans[0].ID != "oc-go" || payload.Plans[1].ID != "oc-go-plus" {
		t.Fatalf("unexpected Plans: %+v", payload.Plans)
	}

	if len(payload.Models) != 3 {
		t.Fatalf("len(Models) = %d, want 3: %+v", len(payload.Models), payload.Models)
	}
	modelsByID := make(map[string]models.AIModel)
	for _, m := range payload.Models {
		modelsByID[m.ID] = m
	}
	for _, want := range []string{"deepseek-v4.1-flash-1214", "glm-5.3", "partial-only-go"} {
		if _, ok := modelsByID[want]; !ok {
			t.Fatalf("missing model %q in %v", want, modelsByID)
		}
	}

	dsModel := modelsByID["deepseek-v4.1-flash-1214"]
	if dsModel.Slug != "deepseek-v4-1-flash-1214" {
		t.Fatalf("deepseek slug = %q, want deepseek-v4-1-flash-1214", dsModel.Slug)
	}
	if dsModel.Name != "DeepSeek V4.1 Flash 1214" {
		t.Fatalf("deepseek name = %q, want DeepSeek V4.1 Flash 1214", dsModel.Name)
	}
	if dsModel.ReleaseDate == nil || *dsModel.ReleaseDate != "2026-10-01" {
		t.Fatalf("deepseek ReleaseDate = %v, want 2026-10-01 (must not be overwritten by models.dev)", dsModel.ReleaseDate)
	}

	glmModel := modelsByID["glm-5.3"]
	if glmModel.IntelligenceIndex == nil || *glmModel.IntelligenceIndex != 31.7 {
		t.Fatalf("glm IntelligenceIndex = %v, want 31.7", glmModel.IntelligenceIndex)
	}
	if glmModel.ReleaseDate == nil || *glmModel.ReleaseDate != "2026-10-15" {
		t.Fatalf("glm ReleaseDate = %v, want 2026-10-15 (filled from models.dev)", glmModel.ReleaseDate)
	}

	if len(payload.Pricing) != 4 {
		t.Fatalf("len(Pricing) = %d, want 4: %+v", len(payload.Pricing), payload.Pricing)
	}
	pricingByKey := make(map[string]models.ModelPricing)
	for _, pr := range payload.Pricing {
		pricingByKey[pr.ModelID+":"+string(pr.Tier)] = pr
	}
	dsStd := pricingByKey["deepseek-v4.1-flash-1214:standard"]
	if dsStd.Input != 0.15 || dsStd.Output != 0.6 || dsStd.CacheRead != 0.003 {
		t.Fatalf("deepseek standard pricing = %+v, want 0.15/0.6/0.003", dsStd)
	}
	dsPeak := pricingByKey["deepseek-v4.1-flash-1214:peak"]
	if dsPeak.Input != 0.3 || dsPeak.Output != 1.2 || dsPeak.CacheRead != 0.006 || dsPeak.PeakSchedule == nil || *dsPeak.PeakSchedule == "" {
		t.Fatalf("deepseek peak pricing = %+v, want 0.3/1.2/0.006 with schedule", dsPeak)
	}
	if _, ok := pricingByKey["glm-5.3:standard"]; !ok {
		t.Fatalf("missing glm-5.3 standard pricing in %v", pricingByKey)
	}
	if _, ok := pricingByKey["partial-only-go:standard"]; !ok {
		t.Fatalf("missing partial-only-go standard pricing in %v", pricingByKey)
	}
	for _, key := range []string{"paid-no-rates:standard", "unlisted-embedding-model:standard", "free-promo-model:standard"} {
		if _, ok := pricingByKey[key]; ok {
			t.Fatalf("unexpected pricing %q present", key)
		}
	}

	if len(payload.PlanModels) != 5 {
		t.Fatalf("len(PlanModels) = %d, want 5: %+v", len(payload.PlanModels), payload.PlanModels)
	}
	pmByKey := make(map[string]models.PlanModelEstimate)
	for _, pm := range payload.PlanModels {
		pmByKey[pm.PlanID+":"+pm.ModelID] = pm
		if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenCodeAPIURL {
			t.Fatalf("PlanModel %s:%s SourceURL = %v, want %s", pm.PlanID, pm.ModelID, pm.SourceURL, crawl.OpenCodeAPIURL)
		}
		if pm.FetchedAt == nil || !pm.FetchedAt.Equal(fetchedAt) {
			t.Fatalf("PlanModel %s:%s FetchedAt = %v, want %v", pm.PlanID, pm.ModelID, pm.FetchedAt, fetchedAt)
		}
	}

	if p5, wk, mo := estTriple(t, pmByKey["oc-go:deepseek-v4.1-flash-1214"]); p5 != 43300 || wk != 108000 || mo != 216000 {
		t.Fatalf("deepseek oc-go = %v/%v/%v, want 43300/108000/216000", p5, wk, mo)
	}
	if pmByKey["oc-go:deepseek-v4.1-flash-1214"].MonthlyCreditsUSD != 100 {
		t.Fatalf("deepseek oc-go credits = %v, want 100", pmByKey["oc-go:deepseek-v4.1-flash-1214"].MonthlyCreditsUSD)
	}
	if p5, wk, mo := estTriple(t, pmByKey["oc-go-plus:deepseek-v4.1-flash-1214"]); p5 != 86700 || wk != 217000 || mo != 434000 {
		t.Fatalf("deepseek oc-go-plus = %v/%v/%v, want 86700/217000/434000", p5, wk, mo)
	}
	if p5, wk, mo := estTriple(t, pmByKey["oc-go:glm-5.3"]); p5 != 3690 || wk != 9220 || mo != 18400 {
		t.Fatalf("glm oc-go = %v/%v/%v, want 3690/9220/18400", p5, wk, mo)
	}
	if p5, wk, mo := estTriple(t, pmByKey["oc-go-plus:glm-5.3"]); p5 != 14800 || wk != 37000 || mo != 74000 {
		t.Fatalf("glm oc-go-plus = %v/%v/%v, want 14800/37000/74000", p5, wk, mo)
	}

	partialPM, ok := pmByKey["oc-go:partial-only-go"]
	if !ok {
		t.Fatalf("missing oc-go:partial-only-go in %v", pmByKey)
	}
	if partialPM.MonthlyCreditsUSD != 60 {
		t.Fatalf("partial oc-go credits = %v, want 60", partialPM.MonthlyCreditsUSD)
	}
	if p5, wk, mo := estTriple(t, partialPM); p5 != 822 || wk != 2060 || mo != 4110 {
		t.Fatalf("partial oc-go = %v/%v/%v, want 822/2060/4110", p5, wk, mo)
	}
	if _, ok := pmByKey["oc-go-plus:partial-only-go"]; ok {
		t.Fatalf("unexpected oc-go-plus:partial-only-go row (no go-plus usage in API)")
	}

	t.Run("returns ErrEmptyCrawlResult when only no-rates models survive", func(t *testing.T) {
		onlyNoRates := []byte(`{"object":"list","data":[{"id":"paid-no-rates","type":"chat","name":"Paid No Rates","go":{"monthly_usage":{"go":45}}}]}`)
		if _, err := buildProviderData(onlyNoRates, fetchedAt, ""); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("err = %v, want errors.Is(_, ErrEmptyCrawlResult)", err)
		}
	})

	t.Run("honors custom SourceURL and defaults blank to API URL", func(t *testing.T) {
		res, err := buildProviderData([]byte(glm53APIBody), fetchedAt, "https://custom.example/go")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.PlanModels) != 2 {
			t.Fatalf("len(PlanModels) = %d, want 2", len(res.PlanModels))
		}
		for _, pm := range res.PlanModels {
			if pm.SourceURL == nil || *pm.SourceURL != "https://custom.example/go" {
				t.Fatalf("SourceURL = %v, want https://custom.example/go", pm.SourceURL)
			}
		}

		res, err = buildProviderData([]byte(glm53APIBody), fetchedAt, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, pm := range res.PlanModels {
			if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenCodeAPIURL {
				t.Fatalf("blank SourceURL = %v, want %s", pm.SourceURL, crawl.OpenCodeAPIURL)
			}
		}
	})

	t.Run("returns parse error for invalid OpenCodeAPI JSON", func(t *testing.T) {
		if _, err := buildProviderData([]byte(`{broken`), fetchedAt, ""); err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("expected JSON parse error, got %v", err)
		}
	})
}

func TestBuildOpenCodeProviderDataKeepsFastVariantEstimates(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	apiJSON := []byte(`{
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
				"go": { "monthly_usage": { "go": 100, "go-plus": 200 } }
			},
			{
				"id": "deepseek-v4.1-flash-fast",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash 1214 Fast",
				"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
				"cost": {
					"text": {
						"input": { "price": 0.3, "cache": { "read": 0.006 } },
						"output": { "price": 1.2 }
					}
				},
				"go": { "monthly_usage": { "go": 20, "go-plus": 80 } }
			}
		]
	}`)

	data, err := buildProviderData(apiJSON, fetchedAt, "")
	if err != nil {
		t.Fatalf("buildProviderData error: %v", err)
	}
	if len(data.Models) != 2 {
		t.Fatalf("len(Models) = %d, want 2: %+v", len(data.Models), data.Models)
	}
	byKey := make(map[string]models.PlanModelEstimate)
	for _, pm := range data.PlanModels {
		byKey[pm.PlanID+":"+pm.ModelID] = pm
	}
	if len(data.PlanModels) != 4 {
		t.Fatalf("len(PlanModels) = %d, want 4: %+v", len(data.PlanModels), data.PlanModels)
	}
	if p5, wk, mo := estTriple(t, byKey["oc-go:deepseek-v4.1-flash-fast"]); p5 != 4300 || wk != 10800 || mo != 21500 {
		t.Fatalf("fast oc-go = %v/%v/%v, want 4300/10800/21500", p5, wk, mo)
	}
	if pm := byKey["oc-go:deepseek-v4.1-flash-fast"]; pm.MonthlyCreditsUSD != 20 {
		t.Fatalf("fast oc-go credits = %v, want 20", pm.MonthlyCreditsUSD)
	}
	if p5, wk, mo := estTriple(t, byKey["oc-go-plus:deepseek-v4.1-flash-fast"]); p5 != 17200 || wk != 43000 || mo != 86000 {
		t.Fatalf("fast oc-go-plus = %v/%v/%v, want 17200/43000/86000", p5, wk, mo)
	}
	if pm := byKey["oc-go-plus:deepseek-v4.1-flash-fast"]; pm.MonthlyCreditsUSD != 80 {
		t.Fatalf("fast oc-go-plus credits = %v, want 80", pm.MonthlyCreditsUSD)
	}
}

func TestBuildOpenCodeProviderDataMapsHy4FlashIDToHy41Flash(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	apiJSON := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "hy4-flash",
				"type": "chat",
				"name": "Hy4.1 flash",
				"canonical_id": "tencent/hy4-flash",
				"cost": {
					"text": {
						"input": { "price": 0.07, "cache": { "read": 0.003 } },
						"output": { "price": 0.281 }
					}
				},
				"go": { "monthly_usage": { "go": 100, "go-plus": 200 } }
			}
		]
	}`)

	data, err := buildProviderData(apiJSON, fetchedAt, "")
	if err != nil {
		t.Fatalf("buildProviderData error: %v", err)
	}
	if len(data.Models) != 1 || data.Models[0].ID != "hy4.1-flash" || data.Models[0].Slug != "hy4-1-flash" {
		t.Fatalf("models = %+v, want single model hy4.1-flash (slug hy4-1-flash)", data.Models)
	}
	if len(data.Pricing) != 1 || data.Pricing[0].ModelID != "hy4.1-flash" || data.Pricing[0].ProviderID != "opencode" ||
		data.Pricing[0].Input != 0.07 || data.Pricing[0].Output != 0.281 || data.Pricing[0].CacheRead != 0.003 {
		t.Fatalf("pricing = %+v, want opencode hy4.1-flash 0.07/0.281/0.003", data.Pricing)
	}

	byKey := make(map[string]models.PlanModelEstimate)
	for _, pm := range data.PlanModels {
		byKey[pm.PlanID+":"+pm.ModelID] = pm
	}
	if len(byKey) != 2 {
		t.Fatalf("plan models = %+v, want 2 estimates on hy4.1-flash", data.PlanModels)
	}
	if p5, wk, mo := estTriple(t, byKey["oc-go:hy4.1-flash"]); p5 != 60700 || wk != 152000 || mo != 304000 {
		t.Fatalf("hy4.1-flash oc-go = %v/%v/%v, want 60700/152000/304000 (hy4-flash API shape)", p5, wk, mo)
	}
	if pm := byKey["oc-go:hy4.1-flash"]; pm.MonthlyCreditsUSD != 100 {
		t.Fatalf("oc-go credits = %v, want 100", pm.MonthlyCreditsUSD)
	}
	if p5, wk, mo := estTriple(t, byKey["oc-go-plus:hy4.1-flash"]); p5 != 121000 || wk != 302000 || mo != 605000 {
		t.Fatalf("hy4.1-flash oc-go-plus = %v/%v/%v, want 121000/302000/605000 (hy4-flash API shape)", p5, wk, mo)
	}
	if pm := byKey["oc-go-plus:hy4.1-flash"]; pm.MonthlyCreditsUSD != 200 {
		t.Fatalf("oc-go-plus credits = %v, want 200", pm.MonthlyCreditsUSD)
	}
}
