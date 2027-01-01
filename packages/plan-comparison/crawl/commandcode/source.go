package commandcode

import (
	"context"
	"sync"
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

// Build fetches the Go documentation page (required) and the GOAT page
// (best-effort: failures degrade to a Go-only payload) concurrently, then
// builds provider sync data from both.
func (s *Source) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	var body []byte
	var goatBody []byte
	var err error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		body, err = s.Fetch.Get(ctx, crawl.CommandCodeGoURL)
	}()
	go func() {
		defer wg.Done()
		if b, gerr := s.Fetch.Get(ctx, crawl.CommandCodeGoatURL); gerr == nil {
			goatBody = b
		}
	}()
	wg.Wait()
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return buildProviderData(string(body), string(goatBody), now, crawl.CommandCodeGoURL)
}
