package crawl_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

type mockResponse struct {
	status int
	body   string
	err    error
}

type mockFetcher struct {
	mu       sync.Mutex
	handlers map[string][]mockResponse
	calls    map[string]int
	headers  []string
}

func newMockFetcher(handlers map[string][]mockResponse) *mockFetcher {
	return &mockFetcher{
		handlers: handlers,
		calls:    make(map[string]int),
	}
}

func (m *mockFetcher) fetch(_ context.Context, url, userAgent string) (int, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.headers = append(m.headers, userAgent)
	idx := m.calls[url]
	m.calls[url] = idx + 1

	seq := m.handlers[url]
	if len(seq) == 0 {
		return http.StatusNotFound, []byte("not found"), nil
	}
	respSpec := seq[len(seq)-1]
	if idx < len(seq) {
		respSpec = seq[idx]
	}
	if respSpec.err != nil {
		return 0, nil, respSpec.err
	}
	return respSpec.status, []byte(respSpec.body), nil
}

func TestFetchSourcesRequiredVsOptional(t *testing.T) {
	ctx := context.Background()

	t.Run("retries required OpenCode API once and succeeds even when optional sources fail", func(t *testing.T) {
		apiBody := `{"object":"list","data":[{"id":"m1","name":"Model One","go":{"monthly_usage":{"go":60}}}]}`
		client := newMockFetcher(map[string][]mockResponse{
			crawl.OpenCodeAPIURL: {
				{status: http.StatusServiceUnavailable, body: "busy"},
				{status: http.StatusOK, body: apiBody},
			},
			crawl.OpenCodeConsoleURL: {
				{status: http.StatusInternalServerError, body: "down"},
				{status: http.StatusInternalServerError, body: "still down"},
			},
			crawl.AALeaderboardURL: {
				{err: errors.New("network timeout")},
				{err: errors.New("network timeout")},
			},
			crawl.ModelsDevURL: {
				{status: http.StatusBadGateway, body: "bad gateway"},
				{status: http.StatusBadGateway, body: "bad gateway"},
			},
		})

		raw, err := crawl.FetchSources(ctx, client.fetch)
		if err != nil {
			t.Fatalf("FetchSources unexpected error: %v", err)
		}
		if string(raw.OpenCodeAPI) != apiBody {
			t.Fatalf("OpenCodeAPI = %q, want %q", string(raw.OpenCodeAPI), apiBody)
		}
		if raw.OpenCodeConsoleHTML != "" {
			t.Fatalf("expected empty OpenCodeConsoleHTML on failure, got %q", raw.OpenCodeConsoleHTML)
		}
		if raw.AALeaderboardHTML != "" {
			t.Fatalf("expected empty AALeaderboardHTML on failure, got %q", raw.AALeaderboardHTML)
		}
		if len(raw.ModelsDevJSON) != 0 {
			t.Fatalf("expected empty ModelsDevJSON on failure, got %q", string(raw.ModelsDevJSON))
		}
		if client.calls[crawl.OpenCodeAPIURL] != 2 {
			t.Fatalf("OpenCodeAPI calls = %d, want 2", client.calls[crawl.OpenCodeAPIURL])
		}
		for _, ua := range client.headers {
			if ua != crawl.CrawlerUserAgent {
				t.Fatalf("User-Agent = %q, want %q", ua, crawl.CrawlerUserAgent)
			}
		}
	})

	t.Run("returns error when required OpenCode API fails twice", func(t *testing.T) {
		client := newMockFetcher(map[string][]mockResponse{
			crawl.OpenCodeAPIURL: {
				{status: http.StatusInternalServerError, body: "err1"},
				{err: errors.New("transport down")},
			},
			crawl.OpenCodeConsoleURL: {
				{status: http.StatusOK, body: "<html>console</html>"},
			},
		})

		_, err := crawl.FetchSources(ctx, client.fetch)
		if err == nil {
			t.Fatal("expected error when OpenCode API fails twice")
		}
		if client.calls[crawl.OpenCodeAPIURL] != 2 {
			t.Fatalf("OpenCodeAPI calls = %d, want 2", client.calls[crawl.OpenCodeAPIURL])
		}
	})

	t.Run("returns error when fetch callback is nil", func(t *testing.T) {
		if _, err := crawl.FetchSources(ctx, nil); err == nil {
			t.Fatal("expected error for nil FetchFunc")
		}
	})

	t.Run("populates all four payloads when all sources succeed", func(t *testing.T) {
		apiBody := `{"object":"list","data":[{"id":"m1","name":"Model One","go":{"monthly_usage":{"go":60}}}]}`
		client := newMockFetcher(map[string][]mockResponse{
			crawl.OpenCodeAPIURL:     {{status: http.StatusOK, body: apiBody}},
			crawl.OpenCodeConsoleURL: {{status: http.StatusOK, body: "<html>console</html>"}},
			crawl.AALeaderboardURL:   {{status: http.StatusOK, body: "<html>aa</html>"}},
			crawl.ModelsDevURL:       {{status: http.StatusOK, body: `{"p":{"models":{}}}`}},
		})

		raw, err := crawl.FetchSources(ctx, client.fetch)
		if err != nil {
			t.Fatalf("FetchSources unexpected error: %v", err)
		}
		if string(raw.OpenCodeAPI) != apiBody || raw.OpenCodeConsoleHTML != "<html>console</html>" || raw.AALeaderboardHTML != "<html>aa</html>" || string(raw.ModelsDevJSON) != `{"p":{"models":{}}}` {
			t.Fatalf("unexpected RawSources: %+v", raw)
		}
	})
}

func TestAALeaderboardAndModelsDev(t *testing.T) {
	t.Run("ParseLeaderboardIntel extracts initialModels, unescapes, drops estimated and null", func(t *testing.T) {
		const q = `\"`
		html := `<script>self.__next_f.push([1,"7:[` + q + `$` + q + `,` + q + `initialModels` + q + `,[` +
			`{` + q + `slug` + q + `:` + q + `MiMo-V2-6-Pro` + q + `,` + q + `name` + q + `:` + q + `MiMo-V2.6-Pro` + q + `,` + q + `intelligenceIndex` + q + `:29.94,${estFalse}},` +
			`{` + q + `slug` + q + `:` + q + `estimated-m` + q + `,` + q + `name` + q + `:` + q + `Estimated M` + q + `,` + q + `intelligenceIndex` + q + `:40.0,` + q + `intelligenceIndexIsEstimated` + q + `:true},` +
			`{` + q + `slug` + q + `:` + q + `null-m` + q + `,` + q + `name` + q + `:` + q + `Null M` + q + `,` + q + `intelligenceIndex` + q + `:null,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `mimo-v2-6-pro` + q + `,` + q + `name` + q + `:` + q + `MiMo-V2.6-Pro` + q + `,` + q + `intelligenceIndex` + q + `:10.0,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `id` + q + `:` + q + `rel-1` + q + `,` + q + `release` + q + `:{` + q + `slug` + q + `:` + q + `deepseek-v4-1-flash-1017` + q + `},` + q + `name` + q + `:` + q + `DeepSeek V4.1 Flash 1017 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:32.64,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `glm-5-3-low` + q + `,` + q + `name` + q + `:` + q + `GLM-5.3 (Low)` + q + `,` + q + `intelligenceIndex` + q + `:23.1,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `glm-5-3` + q + `,` + q + `name` + q + `:` + q + `GLM-5.3 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:31.74,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `tencent-hy4` + q + `,` + q + `name` + q + `:` + q + `Tencent Hy4` + q + `,` + q + `intelligenceIndex` + q + `:34.57,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `tencent-hy4-flash` + q + `,` + q + `name` + q + `:` + q + `Tencent Hy4 Flash` + q + `,` + q + `intelligenceIndex` + q + `:24.34,` + q + `intelligenceIndexIsEstimated` + q + `:false}` +
			`]]\n"])</script>`
		html = strings.ReplaceAll(html, "${estFalse}", q+`intelligenceIndexIsEstimated`+q+`:false`)

		entries := crawl.ParseLeaderboardIntel(html)
		if len(entries) != 6 {
			t.Fatalf("len(entries) = %d, want 6: %+v", len(entries), entries)
		}
		if entries[0].Slug != "mimo-v2-6-pro" || entries[0].Score != 29.9 {
			t.Fatalf("unexpected first entry (should lowercase slug, Round1, keep first dup): %+v", entries[0])
		}
		if entries[1].Slug != "deepseek-v4-1-flash-1017" || entries[1].Score != 32.6 {
			t.Fatalf("unexpected release.slug entry: %+v", entries[1])
		}

		// Override lookup (both provider-prefixed and bare OpenCode ID)
		if got := crawl.ScoreFromLeaderboard(entries, "deepseek/deepseek-v4.1-flash", "DeepSeek V4.1 Flash"); got == nil || *got != 32.6 {
			t.Fatalf("override prefixed Score = %v, want 32.6", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "deepseek-v4.1-flash", "DeepSeek V4.1 Flash"); got == nil || *got != 32.6 {
			t.Fatalf("override bare Score = %v, want 32.6", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "hy4", "Hy4"); got == nil || *got != 34.6 {
			t.Fatalf("Hy4 override Score = %v, want 34.6", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "hy4-flash", "Hy4 flash"); got == nil || *got != 24.3 {
			t.Fatalf("Hy4 flash override Score = %v, want 24.3", got)
		}

		// Generic highest-effort + tier-word matching
		if got := crawl.ScoreFromLeaderboard(entries, "glm-5.3", "GLM-5.3"); got == nil || *got != 31.7 {
			t.Fatalf("GLM-5.3 Score = %v, want 31.7", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "mimo-v2.6-pro", "MiMo V2.6 Pro UltraSpeed"); got == nil || *got != 29.9 {
			t.Fatalf("MiMo UltraSpeed Score = %v, want 29.9", got)
		}
		// Without override, prefixed Tencent label must not match bare name
		if got := crawl.ScoreFromLeaderboard(entries, "other/hy4", "Hy4"); got != nil {
			t.Fatalf("expected nil for unmapped Hy4, got %v", *got)
		}
	})

	t.Run("IndexModelsDev majority vote and newest tie-breaker", func(t *testing.T) {
		raw := []byte(`{
			"chutes":   { "models": { "glm-5.2-fast": { "name": "GLM 5.2 Fast", "release_date": "2026-06-13" } } },
			"requesty": { "models": { "glm-5.2-fast": { "name": "glm-5.2-fast", "release_date": "2026-07-13T00:00:00Z" } } },
			"zai":      { "models": { "glm-5.2-fast": { "name": "GLM-5.2-Fast", "release_date": "2026-07-13" } } },
			"alpha":    { "models": { "tied-model":   { "name": "Tied Model",   "release_date": "2026-08-01" } } },
			"beta":     { "models": { "tied-model":   { "name": "Tied Model",   "release_date": "2026-09-15" } } },
			"broken":   { "models": { "bad":          { "name": "Bad",          "release_date": "soon" } } }
		}`)

		idx := crawl.IndexModelsDev(raw)
		if got := crawl.ModelsDevReleaseDate(idx, "glm-5.2-fast"); got == nil || *got != "2026-07-13" {
			t.Fatalf("majority vote date = %v, want 2026-07-13", got)
		}
		if got := crawl.ModelsDevReleaseDate(idx, "tied-model", "Tied Model"); got == nil || *got != "2026-09-15" {
			t.Fatalf("tie-breaker date = %v, want 2026-09-15", got)
		}
		if got := crawl.ModelsDevReleaseDate(idx, "Bad"); got != nil {
			t.Fatalf("expected nil for invalid date, got %v", *got)
		}
		if got := crawl.ModelsDevReleaseDate(crawl.IndexModelsDev(nil), "glm-5.2-fast"); got != nil {
			t.Fatalf("expected nil for empty index, got %v", *got)
		}
	})
}

func TestBuildOpenCodeDatabaseJoinAndEdgeCases(t *testing.T) {
	fetchedAt := time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC)

	apiJSON := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "deepseek-v4.1-flash",
				"name": "DeepSeek V4.1 Flash",
				"canonical_id": "deepseek/deepseek-v4.1-flash",
				"family": "deepseek-v4.1",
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
				"name": "GLM-5.3",
				"canonical_id": "zhipuai/glm-5.3",
				"family": "glm-5",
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
				"name": "Unlisted Embedding Model",
				"canonical_id": "openai/text-embedding-3-small",
				"cost": { "text": { "input": { "price": 0.02 }, "output": { "price": 0 } } },
				"go": { "monthly_usage": { "go": 10 } }
			},
			{
				"id": "free-promo-model",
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

	payload, err := crawl.BuildOpenCodeDatabase(crawl.BuildInput{
		OpenCodeAPI:         apiJSON,
		OpenCodeConsoleHTML: consoleHTML,
		AALeaderboardHTML:   aaHTML,
		ModelsDevJSON:       modelsDevJSON,
		FetchedAt:           fetchedAt,
	})
	if err != nil {
		t.Fatalf("BuildOpenCodeDatabase unexpected error: %v", err)
	}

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
	if dsModel.IntelligenceIndex == nil || *dsModel.IntelligenceIndex != 32.6 {
		t.Fatalf("deepseek IntelligenceIndex = %v, want 32.6", dsModel.IntelligenceIndex)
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
		emptyAPI := []byte(`{"object":"list","data":[{"id":"free","name":"Free","go":null}]}`)
		_, err := crawl.BuildOpenCodeDatabase(crawl.BuildInput{
			OpenCodeAPI: emptyAPI,
			FetchedAt:   fetchedAt,
		})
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
					"name": "Paid No Rates",
					"go": { "monthly_usage": { "go": 45 } }
				}
			]
		}`)
		if _, err := crawl.BuildOpenCodeDatabase(crawl.BuildInput{
			OpenCodeAPI: singleAPI,
			FetchedAt:   fetchedAt,
		}); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("err = %v, want errors.Is(_, ErrEmptyCrawlResult)", err)
		}

		res, err := crawl.BuildOpenCodeDatabase(crawl.BuildInput{
			OpenCodeAPI:         singleAPI,
			OpenCodeConsoleHTML: `<table><tr><th>Model</th><th>Est</th></tr><tr><th><span>Paid No Rates</span></th><td data-allowance-type="requests"><span data-plan="go">400</span></td></tr></table>`,
			FetchedAt:           fetchedAt,
			SourceURL:           "https://custom.example/go",
		})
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
		_, err := crawl.BuildOpenCodeDatabase(crawl.BuildInput{
			OpenCodeAPI: []byte(`{broken`),
			FetchedAt:   fetchedAt,
		})
		if err == nil || errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("expected JSON parse error, got %v", err)
		}
	})
}
