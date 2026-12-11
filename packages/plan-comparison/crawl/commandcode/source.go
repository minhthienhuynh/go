package commandcode

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the Command Code provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs a Command Code source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultCommandCodeProvider().ID }
func (*Source) Authoritative() bool { return false }

// Build fetches the Go documentation page and builds provider sync data from it.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	body, err := s.Fetch.Get(ctx, crawl.CommandCodeGoURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(string(body), now, crawl.CommandCodeGoURL)
}
