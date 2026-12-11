package service

import (
	"context"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

func (s *Service) fetchAndBuildOpenCode(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	apiJSON, consoleHTML, err := crawl.FetchOpenCode(ctx)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return crawl.BuildOpenCodeProviderData(crawl.BuildInput{
		OpenCodeAPI:         apiJSON,
		OpenCodeConsoleHTML: consoleHTML,
		FetchedAt:           now,
		SourceURL:           crawl.OpenCodeConsoleURL,
	})
}
func (s *Service) fetchAndBuildCommandCode(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	htmlStr, err := crawl.FetchCommandCode(ctx)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return crawl.BuildCommandCodeProviderData(crawl.CommandCodeBuildInput{
		CommandCodeGoHTML: htmlStr,
		FetchedAt:         now,
		SourceURL:         crawl.CommandCodeGoURL,
	})
}
func (s *Service) fetchAndBuildOpenKodo(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	modelsJSON, plansJSON, err := crawl.FetchOpenKodo(ctx)
	if err != nil {
		return models.ProviderSyncData{}, err
	}
	return crawl.BuildOpenKodoProviderData(crawl.OpenKodoBuildInput{
		ModelsJSON: modelsJSON,
		PlansJSON:  plansJSON,
		FetchedAt:  now,
		SourceURL:  crawl.OpenKodoPricingURL,
	})
}

// Transitional adapters (removed in Task 4 when crawl subpackages provide
// real ProviderSource implementations wired by the composition root).

type fetchBuildSource struct {
	id            string
	authoritative bool
	build         func(ctx context.Context, now time.Time) (models.ProviderSyncData, error)
}

func (s fetchBuildSource) ID() string          { return s.id }
func (s fetchBuildSource) Authoritative() bool { return s.authoritative }
func (s fetchBuildSource) Build(ctx context.Context, now time.Time) (models.ProviderSyncData, error) {
	return s.build(ctx, now)
}

func (s *Service) defaultSources() []ProviderSource {
	return []ProviderSource{
		fetchBuildSource{id: models.DefaultProvider().ID, authoritative: true, build: s.fetchAndBuildOpenCode},
		fetchBuildSource{id: models.DefaultCommandCodeProvider().ID, authoritative: false, build: s.fetchAndBuildCommandCode},
		fetchBuildSource{id: models.DefaultOpenKodoProvider().ID, authoritative: false, build: s.fetchAndBuildOpenKodo},
	}
}

type crawlEnricher struct {
	entries []crawl.AAIntelEntry
	md      crawl.ModelsDevIndex
}

func (e crawlEnricher) Enrich(data models.ProviderSyncData) models.ProviderSyncData {
	return crawl.EnrichProviderModels(data, e.entries, e.md)
}

func defaultNewEnricher(ctx context.Context) Enricher {
	aaHTML, mdJSON := crawl.FetchEnrichers(ctx)
	return crawlEnricher{
		entries: crawl.ParseLeaderboardIntel(aaHTML),
		md:      crawl.IndexModelsDev(mdJSON),
	}
}

type noopEnricher struct{}

func (noopEnricher) Enrich(data models.ProviderSyncData) models.ProviderSyncData { return data }
