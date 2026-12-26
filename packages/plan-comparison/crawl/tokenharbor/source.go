package tokenharbor

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the Token Harbor provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs a Token Harbor source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultTokenHarborProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches both SSR pages (required) and builds Agent Pass sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	pricingHTML, modelsHTML, err := crawl.FetchPair(ctx, s.Fetch, crawl.TokenHarborPricingURL, crawl.TokenHarborModelsURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(pricingHTML, modelsHTML, now, crawl.TokenHarborPricingURL)
}
