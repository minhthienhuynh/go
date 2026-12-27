package crawl_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"plancomparison/crawl"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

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
			`{` + q + `slug` + q + `:` + q + `tencent-hy4-flash` + q + `,` + q + `name` + q + `:` + q + `Tencent Hy4 Flash` + q + `,` + q + `intelligenceIndex` + q + `:24.34,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
			`{` + q + `slug` + q + `:` + q + `qwen3-8-flash-next` + q + `,` + q + `name` + q + `:` + q + `Qwen3.8-Flash-Next` + q + `,` + q + `intelligenceIndex` + q + `:28.47,` + q + `intelligenceIndexIsEstimated` + q + `:false}` +
			`]]\n"])</script>`
		html = strings.ReplaceAll(html, "${estFalse}", q+`intelligenceIndexIsEstimated`+q+`:false`)

		entries := crawl.ParseLeaderboardIntel(html)
		if len(entries) != 7 {
			t.Fatalf("len(entries) = %d, want 7: %+v", len(entries), entries)
		}
		if entries[0].Slug != "mimo-v2-6-pro" || math.Abs(entries[0].Score-29.94) > 1e-9 {
			t.Fatalf("unexpected first entry (should lowercase slug, keep first dup): %+v", entries[0])
		}
		if entries[1].Slug != "deepseek-v4-1-flash-1017" || math.Abs(entries[1].Score-32.64) > 1e-9 {
			t.Fatalf("unexpected release.slug entry: %+v", entries[1])
		}

		// Override lookup by bare lowercase ID
		if got := crawl.ScoreFromLeaderboard(entries, "deepseek-v4.1-flash", "DeepSeek V4.1 Flash"); got == nil || math.Abs(*got-32.64) > 1e-9 {
			t.Fatalf("override bare Score = %v, want 32.64", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "deepseek-v4.1-flash-1017", "DeepSeek V4.1 Flash 1017"); got == nil || math.Abs(*got-32.64) > 1e-9 {
			t.Fatalf("override canonical snapshot Score = %v, want 32.64", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "qwen3.8-flash", "Qwen3.8 Flash"); got == nil || math.Abs(*got-28.47) > 1e-9 {
			t.Fatalf("qwen3.8-flash override Score = %v, want 28.47", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "hy4", "Hy4"); got == nil || math.Abs(*got-34.57) > 1e-9 {
			t.Fatalf("Hy4 override Score = %v, want 34.57", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "hy4-flash", "Hy4 flash"); got == nil || math.Abs(*got-24.34) > 1e-9 {
			t.Fatalf("Hy4 flash override Score = %v, want 24.34", got)
		}

		// Generic highest-effort + tier-word matching
		if got := crawl.ScoreFromLeaderboard(entries, "glm-5.3", "GLM-5.3"); got == nil || math.Abs(*got-31.74) > 1e-9 {
			t.Fatalf("GLM-5.3 Score = %v, want 31.74", got)
		}
		if got := crawl.ScoreFromLeaderboard(entries, "mimo-v2.6-pro", "MiMo V2.6 Pro UltraSpeed"); got == nil || math.Abs(*got-29.94) > 1e-9 {
			t.Fatalf("MiMo UltraSpeed Score = %v, want 29.94", got)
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

func TestAAModelSlugs(t *testing.T) {
	const q = `\"`
	html := `<script>[{` + q + `initialModels` + q + `:[` +
		`{` + q + `slug` + q + `:` + q + `qwen3-8-flash-next` + q + `,` + q + `name` + q + `:` + q + `Qwen3.8-Flash-Next` + q + `,` + q + `intelligenceIndex` + q + `:28.5,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `qwen3-8-max` + q + `,` + q + `name` + q + `:` + q + `Qwen3.8 Max (0902)` + q + `,` + q + `intelligenceIndex` + q + `:30.1,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `deepseek-v4-1-flash-1017` + q + `,` + q + `name` + q + `:` + q + `DeepSeek V4.1 Flash 1017 (Max)` + q + `,` + q + `intelligenceIndex` + q + `:32.4,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `glm-5-3-flash` + q + `,` + q + `name` + q + `:` + q + `GLM-5.3-Flash` + q + `,` + q + `intelligenceIndex` + q + `:27.7,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `ling-3-1-flash` + q + `,` + q + `name` + q + `:` + q + `Ling 3.1 Flash 1019` + q + `,` + q + `intelligenceIndex` + q + `:26.4,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `nemotron-3-ultra-550b-a55b` + q + `,` + q + `name` + q + `:` + q + `Nemotron 3 Ultra 550B A55B` + q + `,` + q + `intelligenceIndex` + q + `:31.2,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `tencent-hy4` + q + `,` + q + `name` + q + `:` + q + `Tencent Hy4` + q + `,` + q + `intelligenceIndex` + q + `:34.6,` + q + `intelligenceIndexIsEstimated` + q + `:false},` +
		`{` + q + `slug` + q + `:` + q + `amazon-ergo` + q + `,` + q + `name` + q + `:` + q + `Amazon Ergo` + q + `,` + q + `intelligenceIndex` + q + `:38.02,` + q + `intelligenceIndexIsEstimated` + q + `:false}` +
		`]}]</script>`

	entries := crawl.ParseLeaderboardIntel(html)
	for _, tc := range []struct {
		id   string
		name string
		want float64
	}{
		{"qwen3.8-flash", "Qwen 3.8 Flash", 28.5},
		{"qwen3.8-max-0902", "Qwen 3.8 Max (0902)", 30.1},
		{"deepseek-v4.1-flash", "DeepSeek V4.1 Flash", 32.4},
		{"deepseek-v4.1-flash-fast", "DeepSeek V4.1 Flash Fast", 32.4},
		{"glm-5.3-flashx", "GLM-5.3-FlashX", 27.7},
		{"ling-3.1-flash", "Ling-3.1-Flash", 26.4},
		{"nemotron-3-ultra-550b-a55b", "Nemotron 3 Ultra", 31.2},
		{"hy4-preview", "Hy4 Preview", 34.6},
		{"ergo-1.0", "Ergo 1.0", 38.02},
	} {
		got := crawl.ScoreFromLeaderboard(entries, tc.id, tc.name)
		if got == nil || math.Abs(*got-tc.want) > 1e-9 {
			t.Fatalf("ScoreFromLeaderboard(%q, %q) = %v, want %v", tc.id, tc.name, got, tc.want)
		}
	}

}

func TestEnrichReleaseDateComesOnlyFromModelsDev(t *testing.T) {
	providerDate := "1999-01-01"
	mdJSON := []byte(`{
		"prov1": { "models": {
			"deepseek-v4-pro": { "name": "DeepSeek V4 Pro", "release_date": "2026-11-15" },
			"glm-5.2-fast":    { "name": "GLM 5.2 Fast",    "release_date": "2026-07-13" }
		} }
	}`)
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.ModelsDevURL: mdJSON,
	}})
	data := models.ProviderSyncData{
		Models: []models.AIModel{
			{ID: "deepseek-v4-pro", Name: "DeepSeek V4 Pro", ReleaseDate: &providerDate},
			{ID: "glm-5.2-fast", Name: "GLM 5.2 Fast", ReleaseDate: nil},
			{ID: "no-models-dev-entry", Name: "No ModelsDev Entry", ReleaseDate: &providerDate},
		},
	}

	enriched := enricher.Enrich(data)
	if enriched.Models[0].ReleaseDate == nil || *enriched.Models[0].ReleaseDate != "2026-11-15" {
		t.Fatalf("deepseek-v4-pro ReleaseDate = %v, want models.dev 2026-11-15 over provider 1999-01-01", enriched.Models[0].ReleaseDate)
	}
	if enriched.Models[1].ReleaseDate == nil || *enriched.Models[1].ReleaseDate != "2026-07-13" {
		t.Fatalf("glm-5.2-fast ReleaseDate = %v, want models.dev 2026-07-13 (manual override 2026-06-23 must not apply)", enriched.Models[1].ReleaseDate)
	}
	if enriched.Models[2].ReleaseDate != nil {
		t.Fatalf("no-models-dev-entry ReleaseDate = %v, want nil when models.dev has no entry", *enriched.Models[2].ReleaseDate)
	}
}

func TestEnrichMapsDeepSeekV41FlashEconomyReleaseDate(t *testing.T) {
	mdJSON := []byte(`{
		"tencent-tokenhub": { "models": {
			"deepseek-v4.1-flash-economy": { "name": "DeepSeek V4.1 Flash Economy", "release_date": "2026-09-10" }
		} },
		"volcengine": { "models": {
			"deepseek-v4-1-flash-economy-261214": { "name": "DeepSeek V4.1 Flash 1214 Economy", "release_date": "2026-12-14" }
		} },
		"volcengine-coding-plan": { "models": {
			"deepseek-v4.1-flash-economy": { "name": "DeepSeek V4.1 Flash 1214", "release_date": "2026-12-14" }
		} },
		"hyper": { "models": {
			"deepseek-v4.1-flash-1214-economy": { "name": "DeepSeek V4.1 Flash 1214 (Economy)", "release_date": "1970-01-01" }
		} }
	}`)
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.ModelsDevURL: mdJSON,
	}})
	enriched := enricher.Enrich(models.ProviderSyncData{
		Models: []models.AIModel{
			{ID: "deepseek-v4.1-flash-economy", Name: "DeepSeek V4.1 Flash Eco"},
		},
	})
	if got := enriched.Models[0].ReleaseDate; got == nil || *got != "2026-12-14" {
		t.Fatalf("deepseek-v4.1-flash-economy ReleaseDate = %v, want 2026-12-14", got)
	}
}

func TestEnrichEcoReleaseDateFallsBackToMainModel(t *testing.T) {
	providerDate := "1999-01-01"
	mdJSON := []byte(`{
		"prov1": { "models": {
			"kimi-k3.2-flash":            { "name": "Kimi K3.2 Flash",            "release_date": "2026-12-22" },
			"deepseek-v4.1-flash":         { "name": "DeepSeek V4.1 Flash",         "release_date": "2026-09-10" },
			"deepseek-v4.1-flash-1214":    { "name": "DeepSeek V4.1 Flash 1214",    "release_date": "2026-12-14" },
			"hy4":                         { "name": "Hy4",                         "release_date": "2026-11-04" }
		} }
	}`)
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.ModelsDevURL: mdJSON,
	}})
	enriched := enricher.Enrich(models.ProviderSyncData{
		Models: []models.AIModel{
			{ID: "kimi-k3.2-flash-eco", Name: "Kimi K3.2 Flash Eco", ReleaseDate: &providerDate},
			{ID: "deepseek-v4.1-flash-economy-1214", Name: "DeepSeek V4.1 Flash Economy 1214", ReleaseDate: &providerDate},
			{ID: "deepseek-v4.1-flash-1214-economy", Name: "DeepSeek V4.1 Flash 1214 Economy"},
			{ID: "eco-only", Name: "Eco Only"},
			{ID: "missing-eco", Name: "Missing Eco"},
			{ID: "hy4-preview", Name: "Hy4 Preview", ReleaseDate: &providerDate},
		},
	})

	want := []*string{
		ptr("2026-12-22"),
		ptr("2026-12-14"),
		ptr("2026-12-14"),
		nil,
		nil,
		nil,
	}
	releaseStr := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	for i, m := range enriched.Models {
		if got, wantDate := releaseStr(m.ReleaseDate), releaseStr(want[i]); got != wantDate {
			t.Errorf("model %q ReleaseDate = %s, want %s", m.ID, got, wantDate)
		}
	}
}

func TestEnrichEcoReleaseDatePrefersOwnModelsDevEntry(t *testing.T) {
	mdJSON := []byte(`{
		"prov1": { "models": {
			"foo-eco": { "name": "Foo Eco", "release_date": "2026-05-05" },
			"foo":     { "name": "Foo",     "release_date": "2026-01-01" }
		} }
	}`)
	enricher := crawl.NewEnricher(context.Background(), testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.ModelsDevURL: mdJSON,
	}})
	enriched := enricher.Enrich(models.ProviderSyncData{
		Models: []models.AIModel{
			{ID: "foo-eco", Name: "Foo Eco"},
		},
	})
	if got := enriched.Models[0].ReleaseDate; got == nil || *got != "2026-05-05" {
		t.Fatalf("foo-eco ReleaseDate = %v, want own models.dev entry 2026-05-05", got)
	}
}

func ptr(s string) *string { return &s }
