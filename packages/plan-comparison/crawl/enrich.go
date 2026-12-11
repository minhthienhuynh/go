package crawl

import (
	"context"
	"sync"

	"plancomparison/models"
)

// Enricher decorates provider payloads with AA/models.dev metadata. Indexes
// are fetched and parsed once at construction; fetch failures degrade to
// empty indexes (enrichment is optional and never fails a sync).
type Enricher struct {
	entries []AAIntelEntry
	md      ModelsDevIndex
}

// NewEnricher fetches and parses the AA leaderboard and models.dev indexes via f.
func NewEnricher(ctx context.Context, f Fetcher) *Enricher {
	aaHTML, mdJSON := fetchEnrichers(ctx, f)
	return &Enricher{
		entries: ParseLeaderboardIntel(aaHTML),
		md:      IndexModelsDev(mdJSON),
	}
}

func fetchEnrichers(ctx context.Context, f Fetcher) (aaHTML string, modelsDevJSON []byte) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if body, err := f.Get(ctx, AALeaderboardURL); err == nil {
			aaHTML = string(body)
		}
	}()
	go func() {
		defer wg.Done()
		if body, err := f.Get(ctx, ModelsDevURL); err == nil {
			modelsDevJSON = body
		}
	}()
	wg.Wait()
	return aaHTML, modelsDevJSON
}

// Enrich decorates each model's IntelligenceIndex (from AA v5) and
// ReleaseDate (override map then models.dev when nil).
func (e *Enricher) Enrich(data models.ProviderSyncData) models.ProviderSyncData {
	if len(data.Models) == 0 {
		return data
	}
	enriched := make([]models.AIModel, len(data.Models))
	copy(enriched, data.Models)
	for i := range enriched {
		if len(e.entries) > 0 {
			if score := ScoreFromLeaderboard(e.entries, enriched[i].ID, enriched[i].Name); score != nil {
				enriched[i].IntelligenceIndex = score
			}
		}
		if enriched[i].ReleaseDate == nil {
			if date := LookupReleaseDateOverride(enriched[i].ID); date != nil {
				enriched[i].ReleaseDate = date
			} else if date := ModelsDevReleaseDate(e.md, enriched[i].ID, enriched[i].Name); date != nil {
				enriched[i].ReleaseDate = date
			}
		}
	}
	data.Models = enriched
	return data
}
