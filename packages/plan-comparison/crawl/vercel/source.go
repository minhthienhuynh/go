package vercel

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the Vercel Token Pass provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs a Vercel source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultVercelProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches the official Token Pass markdown page and builds vc-pass sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	body, err := s.Fetch.Get(ctx, crawl.VercelTokenPassURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(string(body), now, crawl.VercelTokenPassURL)
}
