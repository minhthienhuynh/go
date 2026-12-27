package routerplus

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the RouterPlus Pass provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs a RouterPlus source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultRouterPlusProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches the official pricing markdown and builds rp-pass sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	body, err := s.Fetch.Get(ctx, crawl.RouterPlusPricingURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(string(body), now, crawl.RouterPlusPricingURL)
}
