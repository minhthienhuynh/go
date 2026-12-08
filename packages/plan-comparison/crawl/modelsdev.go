package crawl

import (
	"encoding/json"
	"regexp"
	"strings"
)

var releaseDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ModelsDevIndex maps compact model keys to reported release dates and the set
// of provider IDs voting for each date.
type ModelsDevIndex struct {
	byKey map[string]map[string]map[string]struct{}
}

type rawModelsDevProvider struct {
	Models map[string]json.RawMessage `json:"models"`
}

type rawModelsDevModel struct {
	Name        *string `json:"name"`
	ReleaseDate *string `json:"release_date"`
}

func compactModelsDevKey(value string) string {
	return nonAlnumStripRe.ReplaceAllString(strings.ToLower(value), "")
}

// IndexModelsDev builds an in-memory lookup index from a models.dev/api.json payload.
func IndexModelsDev(raw []byte) ModelsDevIndex {
	idx := ModelsDevIndex{
		byKey: make(map[string]map[string]map[string]struct{}),
	}
	if len(raw) == 0 {
		return idx
	}

	var providers map[string]json.RawMessage
	if err := json.Unmarshal(raw, &providers); err != nil {
		return idx
	}

	for providerID, provRaw := range providers {
		var prov rawModelsDevProvider
		if err := json.Unmarshal(provRaw, &prov); err != nil || len(prov.Models) == 0 {
			continue
		}
		for modelID, modRaw := range prov.Models {
			var mod rawModelsDevModel
			if err := json.Unmarshal(modRaw, &mod); err != nil || mod.ReleaseDate == nil {
				continue
			}
			rawDate := *mod.ReleaseDate
			if len(rawDate) < 10 {
				continue
			}
			date := rawDate[:10]
			if !releaseDateRe.MatchString(date) {
				continue
			}

			candidates := []string{modelID}
			if mod.Name != nil {
				candidates = append(candidates, *mod.Name)
			}
			if slash := strings.LastIndexByte(modelID, '/'); slash >= 0 && slash+1 < len(modelID) {
				candidates = append(candidates, modelID[slash+1:])
			}

			seenKeys := make(map[string]struct{}, len(candidates))
			for _, candidate := range candidates {
				key := compactModelsDevKey(candidate)
				if key == "" {
					continue
				}
				if _, dup := seenKeys[key]; dup {
					continue
				}
				seenKeys[key] = struct{}{}

				dates := idx.byKey[key]
				if dates == nil {
					dates = make(map[string]map[string]struct{})
					idx.byKey[key] = dates
				}
				voters := dates[date]
				if voters == nil {
					voters = make(map[string]struct{})
					dates[date] = voters
				}
				voters[providerID] = struct{}{}
			}
		}
	}

	return idx
}

// ReleaseDateOverrides holds curated YYYY-MM-DD release dates for fast/serving
// variants whose upstream models.dev entries inherit the base model's older date.
var ReleaseDateOverrides = map[string]string{
	"glm-5.2-fast":           "2026-06-23",
	"deepseek-v4-flash-fast": "2026-07-31",
}

// LookupReleaseDateOverride returns the curated YYYY-MM-DD release date for a model ID, if any.
func LookupReleaseDateOverride(modelID string) *string {
	if date, ok := ReleaseDateOverrides[strings.ToLower(strings.TrimSpace(modelID))]; ok {
		d := date
		return &d
	}
	return nil
}

// ModelsDevReleaseDate returns the consensus release date (majority vote across
// providers, breaking ties in favor of the newest date) for the provided keys.
func ModelsDevReleaseDate(idx ModelsDevIndex, keys ...string) *string {
	if len(idx.byKey) == 0 || len(keys) == 0 {
		return nil
	}

	votes := make(map[string]map[string]struct{})
	for _, key := range keys {
		compact := compactModelsDevKey(key)
		if compact == "" {
			continue
		}
		for date, providers := range idx.byKey[compact] {
			voters := votes[date]
			if voters == nil {
				voters = make(map[string]struct{}, len(providers))
				votes[date] = voters
			}
			for providerID := range providers {
				voters[providerID] = struct{}{}
			}
		}
	}

	if len(votes) == 0 {
		return nil
	}

	bestDate := ""
	bestCount := -1
	for date, voters := range votes {
		count := len(voters)
		if count > bestCount || (count == bestCount && date > bestDate) {
			bestDate = date
			bestCount = count
		}
	}
	if bestDate == "" {
		return nil
	}
	return &bestDate
}
