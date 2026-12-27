package opendesign

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the OpenDesign provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs an OpenDesign source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultOpenDesignProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches the pricing page Go usage table and Router models catalog
// (both required) and builds OpenDesign Go sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	usageHTML, modelsHTML, err := crawl.FetchPair(ctx, s.Fetch, crawl.OpenDesignPricingURL, crawl.OpenDesignModelsURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(usageHTML, modelsHTML, now, crawl.OpenDesignPricingURL)
}
