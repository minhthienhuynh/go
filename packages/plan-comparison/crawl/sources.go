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
	CommandCodeGoURL   = "https://commandcode.ai/docs/plans/go"
	AALeaderboardURL   = "https://artificialanalysis.ai/leaderboards/models"
	ModelsDevURL       = "https://models.dev/api.json"
)

// FetchFunc performs an HTTP GET request with the provided User-Agent and returns status + body.
type FetchFunc func(ctx context.Context, url, userAgent string) (status int, body []byte, err error)

// RawSources holds the raw payloads retrieved from upstream sources.
type RawSources struct {
	OpenCodeAPI         []byte
	OpenCodeConsoleHTML string
	CommandCodeGoHTML   string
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

	wg.Add(5)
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
		if body, err := fetchWithRetry(ctx, fetch, CommandCodeGoURL); err == nil {
			res.CommandCodeGoHTML = string(body)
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

// FetchEnrichers concurrently retrieves optional AA Leaderboard and models.dev payloads.
func FetchEnrichers(ctx context.Context, fetch FetchFunc) (aaHTML string, modelsDevJSON []byte) {
	if fetch == nil {
		return "", nil
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if body, err := fetchWithRetry(ctx, fetch, AALeaderboardURL); err == nil {
			aaHTML = string(body)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := fetchWithRetry(ctx, fetch, ModelsDevURL); err == nil {
			modelsDevJSON = body
		}
	}()
	wg.Wait()
	return aaHTML, modelsDevJSON
}

// FetchOpenCode retrieves the required OpenCode API JSON and optional Console HTML.
func FetchOpenCode(ctx context.Context, fetch FetchFunc) (apiJSON []byte, consoleHTML string, err error) {
	if fetch == nil {
		return nil, "", errors.New("crawl: fetch function is nil")
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		apiJSON, err = fetchWithRetry(ctx, fetch, OpenCodeAPIURL)
	}()
	go func() {
		defer wg.Done()
		if body, fetchErr := fetchWithRetry(ctx, fetch, OpenCodeConsoleURL); fetchErr == nil {
			consoleHTML = string(body)
		}
	}()
	wg.Wait()
	return apiJSON, consoleHTML, err
}

// FetchCommandCode retrieves Command Code's Go documentation HTML page.
func FetchCommandCode(ctx context.Context, fetch FetchFunc) (string, error) {
	if fetch == nil {
		return "", errors.New("crawl: fetch function is nil")
	}
	body, err := fetchWithRetry(ctx, fetch, CommandCodeGoURL)
	if err != nil {
		return "", err
	}
	return string(body), nil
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
