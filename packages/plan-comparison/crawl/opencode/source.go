package opencode

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

// Source is the OpenCode provider adapter.
type Source struct {
	Fetch crawl.Fetcher
}

// New constructs an OpenCode source backed by f (FrameworkFetcher when nil).
func New(f crawl.Fetcher) *Source {
	if f == nil {
		f = crawl.FrameworkFetcher{}
	}
	return &Source{Fetch: f}
}

func (*Source) ID() string          { return models.DefaultProvider().ID }
func (*Source) Authoritative() bool { return true }

// Build fetches the inference models API and builds provider sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	apiJSON, err := s.Fetch.Get(ctx, crawl.OpenCodeAPIURL)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(apiJSON, now, crawl.OpenCodeAPIURL)
}
