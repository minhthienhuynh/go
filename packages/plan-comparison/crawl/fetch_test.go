package crawl_test

import (
	"context"
	"errors"
	"testing"

	"plancomparison/crawl"
	"plancomparison/models"
)

type fakeFetcher struct {
	bodies map[string][]byte
	err    error
	calls  []string
}

func (f *fakeFetcher) Get(_ context.Context, url string) ([]byte, error) {
	f.calls = append(f.calls, url)
	if f.err != nil {
		return nil, f.err
	}
	if body, ok := f.bodies[url]; ok {
		return body, nil
	}
	return []byte(`{}`), nil
}

func TestNewEnricherDegradesOnFetchFailure(t *testing.T) {
	enricher := crawl.NewEnricher(context.Background(), &fakeFetcher{err: errors.New("upstream down")})

	data := models.ProviderSyncData{
		Provider:   models.Provider{ID: "opencode", Name: "OpenCode Go"},
		Models:     []models.AIModel{{ID: "glm-5", Name: "GLM-5", SupportsText: true}},
		PlanModels: []models.PlanModelEstimate{{PlanID: "oc-go", ModelID: "glm-5", MonthlyCreditsUSD: 60}},
	}
	got := enricher.Enrich(data)
	if got.Provider.Name != "OpenCode Go" || len(got.Models) != 1 || got.Models[0].IntelligenceIndex != nil {
		t.Fatalf("enrichment must degrade to unchanged data on fetch failure, got %+v", got)
	}
}
