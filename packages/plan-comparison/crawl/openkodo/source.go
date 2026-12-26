package openkodo

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the OpenKodo provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs an OpenKodo source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultOpenKodoProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches both public API payloads (required) and builds Lite/Go sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	modelsJSON, plansJSON, err := crawl.FetchPair(ctx, s.Fetch, crawl.OpenKodoModelsURL, crawl.OpenKodoPlansURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(modelsJSON, plansJSON, now, crawl.OpenKodoPricingURL)
}
