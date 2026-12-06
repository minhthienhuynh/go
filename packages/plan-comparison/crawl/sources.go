package crawl

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Upstream URLs and crawler User-Agent header.
const (
	CrawlerUserAgent   = "Mozilla/5.0 (plan-comparison-crawler)"
	OpenCodeAPIURL     = "https://opencode.ai/inference/go/v1/models"
	OpenCodeConsoleURL = "https://opencode.ai/console/go"
	AALeaderboardURL   = "https://artificialanalysis.ai/leaderboards/models"
	ModelsDevURL       = "https://models.dev/api.json"
)

// FetchFunc performs an HTTP GET request with the provided User-Agent and returns status + body.
type FetchFunc func(ctx context.Context, url, userAgent string) (status int, body []byte, err error)

// RawSources holds the raw payloads retrieved from upstream sources.
type RawSources struct {
	OpenCodeAPI         []byte
	OpenCodeConsoleHTML string
	AALeaderboardHTML   string
	ModelsDevJSON       []byte
}

// FetchSources fetches the required OpenCode API payload and optional enricher
// payloads concurrently, retrying each request once on failure.
func FetchSources(ctx context.Context, fetch FetchFunc) (RawSources, error) {
	if fetch == nil {
		return RawSources{}, errors.New("crawl: fetch function is nil")
	}

	var (
		res    RawSources
		apiErr error
		wg     sync.WaitGroup
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		res.OpenCodeAPI, apiErr = fetchWithRetry(ctx, fetch, OpenCodeAPIURL)
	}()
	go func() {
		defer wg.Done()
		if body, err := fetchWithRetry(ctx, fetch, OpenCodeConsoleURL); err == nil {
			res.OpenCodeConsoleHTML = string(body)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := fetchWithRetry(ctx, fetch, AALeaderboardURL); err == nil {
			res.AALeaderboardHTML = string(body)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := fetchWithRetry(ctx, fetch, ModelsDevURL); err == nil {
			res.ModelsDevJSON = body
		}
	}()
	wg.Wait()

	if apiErr != nil {
		return RawSources{}, apiErr
	}
	return res, nil
}

func fetchWithRetry(ctx context.Context, fetch FetchFunc, url string) ([]byte, error) {
	var lastErr error
	for range 2 {
		status, body, err := fetch(ctx, url, CrawlerUserAgent)
		if err == nil && status >= 200 && status < 300 {
			return body, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("HTTP %d for %s", status, url)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}
