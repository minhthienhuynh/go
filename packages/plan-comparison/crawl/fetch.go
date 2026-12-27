package crawl

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/httpclient"
)

// Upstream URLs and crawler User-Agent header.
const (
	CrawlerUserAgent      = "Mozilla/5.0 (plan-comparison-crawler)"
	OpenCodeAPIURL        = "https://opencode.ai/inference/go/v1/models"
	CommandCodeGoURL      = "https://commandcode.ai/docs/plans/go"
	CommandCodeGoatURL    = "https://commandcode.ai/docs/plans/goat"
	OpenKodoModelsURL     = "https://openkodo.ai/api/public/models"
	OpenKodoPlansURL      = "https://openkodo.ai/api/public/plans"
	OpenKodoPricingURL    = "https://openkodo.ai/pricing"
	TokenHarborPricingURL = "https://tokenharbor.ai/pricing"
	TokenHarborModelsURL  = "https://tokenharbor.ai/models"
	VercelTokenPassURL    = "https://vercel.com/docs/ai-gateway/token-pass.md"
	OpenDesignPricingURL  = "https://open-design.ai/pricing/"
	OpenDesignModelsURL   = "https://router.open-design.ai/models/"
	RouterPlusPricingURL  = "https://app.routerplus.com/docs/pricing.md"
	AALeaderboardURL      = "https://artificialanalysis.ai/leaderboards/models"
	ModelsDevURL          = "https://models.dev/api.json"
)

// ErrEmptyCrawlResult indicates that a crawl yielded zero valid paid models or plan rows.
var ErrEmptyCrawlResult = errors.New("crawl: empty crawl result")

// Fetcher retrieves a URL body. It is the port provider adapters depend on;
// FrameworkFetcher is the production implementation.
type Fetcher interface {
	Get(ctx context.Context, url string) ([]byte, error)
}

// FrameworkFetcher fetches via the framework httpclient: two attempts, each
// bounded, and non-2xx responses surfaced as errors.
type FrameworkFetcher struct{}

func (FrameworkFetcher) Get(ctx context.Context, url string) ([]byte, error) {
	res, err := httpclient.Headers(map[string]string{"User-Agent": CrawlerUserAgent}).
		Timeout(20*time.Second).
		TotalTimeout(20*time.Second).
		Retry(2, 250*time.Millisecond).
		EnsureSuccessful().
		Get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return res.Body, nil
}

// FetchPair fetches two URLs concurrently; both are required and the first
// error (models-side preferred) is returned.
func FetchPair(ctx context.Context, f Fetcher, url1, url2 string) ([]byte, []byte, error) {
	var body1, body2 []byte
	var err1, err2 error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		body1, err1 = f.Get(ctx, url1)
	}()
	go func() {
		defer wg.Done()
		body2, err2 = f.Get(ctx, url2)
	}()
	wg.Wait()
	if err1 != nil {
		return nil, nil, err1
	}
	if err2 != nil {
		return nil, nil, err2
	}
	return body1, body2, nil
}
