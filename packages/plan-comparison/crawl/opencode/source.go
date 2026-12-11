package opencode

import (
	"context"
	"sync"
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

// Build fetches the inference API (required) and Console estimates (optional)
// concurrently, then joins them into provider sync data.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	var apiJSON []byte
	var consoleHTML string
	var apiErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		apiJSON, apiErr = s.Fetch.Get(ctx, crawl.OpenCodeAPIURL)
	}()
	go func() {
		defer wg.Done()
		if body, err := s.Fetch.Get(ctx, crawl.OpenCodeConsoleURL); err == nil {
			consoleHTML = string(body)
		}
	}()
	wg.Wait()
	if apiErr != nil {
		return models.ProviderSyncData{}, apiErr
	}
	return buildProviderData(apiJSON, consoleHTML, now, crawl.OpenCodeConsoleURL)
}
