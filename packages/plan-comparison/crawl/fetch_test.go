package crawl_test

import (
	"context"
	"errors"
	"testing"

	"plancomparison/crawl"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

func TestNewEnricherDegradesOnFetchFailure(t *testing.T) {
	enricher := crawl.NewEnricher(context.Background(), &testutil.FakeFetcher{Err: errors.New("upstream down")})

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
