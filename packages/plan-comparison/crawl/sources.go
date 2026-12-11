package crawl

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/httpclient"
)

// Upstream URLs and crawler User-Agent header.
const (
	CrawlerUserAgent   = "Mozilla/5.0 (plan-comparison-crawler)"
	OpenCodeAPIURL     = "https://opencode.ai/inference/go/v1/models"
	OpenCodeConsoleURL = "https://opencode.ai/console/go"
	CommandCodeGoURL   = "https://commandcode.ai/docs/plans/go"
	OpenKodoModelsURL  = "https://openkodo.ai/api/public/models"
	OpenKodoPlansURL   = "https://openkodo.ai/api/public/plans"
	OpenKodoPricingURL = "https://openkodo.ai/pricing"
	AALeaderboardURL   = "https://artificialanalysis.ai/leaderboards/models"
	ModelsDevURL       = "https://models.dev/api.json"
)

// get fetches url with the framework client: two attempts, each bounded, and
// non-2xx responses surfaced as errors.
func get(ctx context.Context, url string) ([]byte, error) {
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

// FetchEnrichers concurrently retrieves optional AA Leaderboard and models.dev payloads.
func FetchEnrichers(ctx context.Context) (aaHTML string, modelsDevJSON []byte) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if body, err := get(ctx, AALeaderboardURL); err == nil {
			aaHTML = string(body)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := get(ctx, ModelsDevURL); err == nil {
			modelsDevJSON = body
		}
	}()
	wg.Wait()
	return aaHTML, modelsDevJSON
}

// FetchOpenCode retrieves the required OpenCode API JSON and optional Console HTML.
func FetchOpenCode(ctx context.Context) (apiJSON []byte, consoleHTML string, err error) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		apiJSON, err = get(ctx, OpenCodeAPIURL)
	}()
	go func() {
		defer wg.Done()
		if body, fetchErr := get(ctx, OpenCodeConsoleURL); fetchErr == nil {
			consoleHTML = string(body)
		}
	}()
	wg.Wait()
	return apiJSON, consoleHTML, err
}

// FetchCommandCode retrieves Command Code's Go documentation HTML page.
func FetchCommandCode(ctx context.Context) (string, error) {
	body, err := get(ctx, CommandCodeGoURL)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// FetchOpenKodo retrieves OpenKodo's public models and plans JSON payloads.
// Both are required: models carry pricing/metadata, plans carry Lite allowances and windows.
func FetchOpenKodo(ctx context.Context) (modelsJSON []byte, plansJSON []byte, err error) {
	var modelsErr, plansErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		modelsJSON, modelsErr = get(ctx, OpenKodoModelsURL)
	}()
	go func() {
		defer wg.Done()
		plansJSON, plansErr = get(ctx, OpenKodoPlansURL)
	}()
	wg.Wait()
	if modelsErr != nil {
		return nil, nil, modelsErr
	}
	if plansErr != nil {
		return nil, nil, plansErr
	}
	return modelsJSON, plansJSON, nil
}
