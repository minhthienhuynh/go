package crawl

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
)

// AAIntelEntry holds a parsed Artificial Analysis Intelligence Index entry.
type AAIntelEntry struct {
	Label string
	Score float64
	Slug  string
}

// AAModelOverride maps a bare lowercase model ID to an explicit AA leaderboard slug and label.
type AAModelOverride struct {
	Slug  string
	Label string
}

// AAModelSlugs contains curated overrides for snapshots/aliases where generic
// name matching cannot resolve the AA leaderboard entry safely.
var AAModelSlugs = map[string]AAModelOverride{
	"qwen3.8-flash":              {Slug: "qwen3-8-flash-next", Label: "Qwen3.8-Flash-Next"},
	"qwen3.8-max-0902":           {Slug: "qwen3-8-max", Label: "Qwen3.8 Max (0902)"},
	"deepseek-v4-pro":            {Slug: "deepseek-v4-pro", Label: "DeepSeek V4 Pro 0813 (Max)"},
	"deepseek-v4.1-flash":        {Slug: "deepseek-v4-1-flash-1017", Label: "DeepSeek V4.1 Flash 1017 (Max)"},
	"deepseek-v4.1-flash-fast":   {Slug: "deepseek-v4-1-flash-1017", Label: "DeepSeek V4.1 Flash 1017 (Max)"},
	"hy4":                        {Slug: "tencent-hy4", Label: "Tencent Hy4"},
	"hy4-flash":                  {Slug: "tencent-hy4-flash", Label: "Tencent Hy4 Flash"},
	"glm-5.3-flashx":             {Slug: "glm-5-3-flash", Label: "GLM-5.3-Flash"},
	"ling-3.1-flash":             {Slug: "ling-3-1-flash", Label: "Ling 3.1 Flash 1019"},
	"nemotron-3-ultra-550b-a55b": {Slug: "nemotron-3-ultra-550b-a55b", Label: "Nemotron 3 Ultra 550B A55B"},
	"ergo-1.0":                   {Slug: "amazon-ergo", Label: "Amazon Ergo"},
}

var baseVariantSuffixes = []string{
	"-highspeed",
	"-ultraspeed",
	"-vision-exp",
	"-experimental",
	"-contributor",
	"-speed",
	"-fast",
	"-preview",
	"-latest",
	"-beta",
	"-paid",
	"-free",
	"-eco",
	"-exp",
}

var snapshotDateSuffixRe = regexp.MustCompile(`-\d{4}$`)

// BaseModelCandidates returns ordered sibling base model ID candidates derived by
// stripping serving/edition/snapshot suffixes from id (never stripping "-flash").
func BaseModelCandidates(id string) []string {
	cur := strings.ToLower(strings.TrimSpace(id))
	if cur == "" {
		return nil
	}

	var candidates []string
	seen := map[string]struct{}{cur: {}}
	for {
		next := stripVariantSuffixOnce(cur)
		if next == "" {
			break
		}
		if _, dup := seen[next]; dup {
			break
		}
		seen[next] = struct{}{}
		candidates = append(candidates, next)
		cur = next
	}
	return candidates
}

func stripVariantSuffixOnce(id string) string {
	if strings.HasSuffix(id, "-flashx") {
		return strings.TrimSuffix(id, "x")
	}
	for _, suffix := range baseVariantSuffixes {
		if strings.HasSuffix(id, suffix) && len(id) > len(suffix) {
			return strings.TrimSuffix(id, suffix)
		}
	}
	if loc := snapshotDateSuffixRe.FindStringIndex(id); loc != nil && loc[0] > 0 {
		return id[:loc[0]]
	}
	return ""
}

var nonAlnumStripRe = regexp.MustCompile(`[^a-z0-9]`)

var tierWords = map[string]struct{}{
	"fast":         {},
	"highspeed":    {},
	"ultraspeed":   {},
	"speed":        {},
	"preview":      {},
	"exp":          {},
	"experimental": {},
	"latest":       {},
	"beta":         {},
	"paid":         {},
	"free":         {},
}

func aaModelKey(name string) string {
	stripped := parentheticalRe.ReplaceAllString(name, " ")
	return nonAlnumStripRe.ReplaceAllString(strings.ToLower(stripped), "")
}

func tailIsTier(longer, shorter string) bool {
	if !strings.HasPrefix(longer, shorter) {
		return false
	}
	_, ok := tierWords[longer[len(shorter):]]
	return ok
}

// LabelMatchesModel reports whether an AA leaderboard label and model name denote
// the same underlying model (ignoring parentheticals and trailing serving-tier words).
func LabelMatchesModel(modelName, label string) bool {
	model := aaModelKey(modelName)
	page := aaModelKey(label)
	if model == "" || page == "" {
		return false
	}
	if model == page {
		return true
	}
	return tailIsTier(model, page) || tailIsTier(page, model)
}

type aaRawRow struct {
	ID                           *string  `json:"id"`
	Slug                         *string  `json:"slug"`
	Name                         *string  `json:"name"`
	IntelligenceIndex            *float64 `json:"intelligenceIndex"`
	IntelligenceIndexIsEstimated *bool    `json:"intelligenceIndexIsEstimated"`
	Release                      *struct {
		Slug *string `json:"slug"`
	} `json:"release"`
}

// ParseLeaderboardIntel extracts non-estimated Artificial Analysis Intelligence Index
// scores from the `/leaderboards/models` Next.js Flight payload.
func ParseLeaderboardIntel(html string) []AAIntelEntry {
	const marker = "initialModels"
	from := 0
	for {
		rel := strings.Index(html[from:], marker)
		if rel < 0 {
			return nil
		}
		keyIdx := from + rel
		openRel := strings.IndexByte(html[keyIdx+len(marker):], '[')
		if openRel < 0 {
			return nil
		}
		start := keyIdx + len(marker) + openRel
		raw, ok := balancedBracketSlice(html, start)
		if ok {
			if rows, parsed := parseAARowsJSON(raw); parsed {
				return buildAAEntries(rows)
			}
		}
		from = start + 1
	}
}

func balancedBracketSlice(s string, start int) (string, bool) {
	return balancedDelimiterSlice(s, start, '[', ']')
}

func balancedDelimiterSlice(s string, start int, openCh, closeCh byte) (string, bool) {
	if start < 0 || start >= len(s) || s[start] != openCh {
		return "", false
	}
	depth := 0
	inString := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' {
			i++
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch ch {
		case openCh:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

func parseAARowsJSON(raw string) ([]json.RawMessage, bool) {
	var rows []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &rows); err == nil {
		return rows, true
	}
	unescaped := strings.ReplaceAll(raw, `\"`, `"`)
	unescaped = strings.ReplaceAll(unescaped, `\\`, `\`)
	if err := json.Unmarshal([]byte(unescaped), &rows); err == nil {
		return rows, true
	}
	return nil, false
}

func buildAAEntries(rawRows []json.RawMessage) []AAIntelEntry {
	var entries []AAIntelEntry
	seen := make(map[string]bool)

	for _, rawRow := range rawRows {
		var row aaRawRow
		if err := json.Unmarshal(rawRow, &row); err != nil {
			continue
		}

		var slug string
		hasTopSlug := false
		if row.Slug != nil && *row.Slug != "" {
			slug = strings.ToLower(*row.Slug)
			hasTopSlug = true
		} else if row.Release != nil && row.Release.Slug != nil && *row.Release.Slug != "" {
			slug = strings.ToLower(*row.Release.Slug)
		}

		if slug == "" || row.Name == nil || *row.Name == "" {
			continue
		}

		dedupeKey := slug
		if !hasTopSlug {
			if row.ID != nil && *row.ID != "" {
				dedupeKey = *row.ID
			} else {
				dedupeKey = slug + ":" + *row.Name
			}
		}
		if seen[dedupeKey] {
			continue
		}
		if row.IntelligenceIndexIsEstimated != nil && *row.IntelligenceIndexIsEstimated {
			continue
		}
		if row.IntelligenceIndex == nil || math.IsNaN(*row.IntelligenceIndex) || math.IsInf(*row.IntelligenceIndex, 0) {
			continue
		}

		seen[dedupeKey] = true
		entries = append(entries, AAIntelEntry{
			Label: *row.Name,
			Score: *row.IntelligenceIndex,
			Slug:  slug,
		})
	}
	return entries
}

func lookupAAOverride(modelID string) (AAModelOverride, bool) {
	lowerID := strings.ToLower(strings.TrimSpace(modelID))
	if lowerID == "" {
		return AAModelOverride{}, false
	}
	if ov, ok := AAModelSlugs[lowerID]; ok {
		return ov, true
	}
	return AAModelOverride{}, false
}

// ScoreFromLeaderboard returns the highest Intelligence Index score matching
// modelID (via AAModelSlugs overrides), modelName (via LabelMatchesModel),
// or base-model candidates derived by stripping serving/edition/snapshot suffixes.
func ScoreFromLeaderboard(entries []AAIntelEntry, modelID, modelName string) *float64 {
	if len(entries) == 0 {
		return nil
	}

	if ov, ok := lookupAAOverride(modelID); ok {
		if best := scoreForOverride(entries, ov); best != nil {
			return best
		}
	}

	if best := bestScore(entries, func(e AAIntelEntry) bool {
		return LabelMatchesModel(modelName, e.Label)
	}); best != nil {
		return best
	}

	for _, candidate := range BaseModelCandidates(modelID) {
		if ov, ok := lookupAAOverride(candidate); ok {
			if best := scoreForOverride(entries, ov); best != nil {
				return best
			}
		}
		if best := bestScore(entries, func(e AAIntelEntry) bool {
			return LabelMatchesModel(candidate, e.Label)
		}); best != nil {
			return best
		}
	}

	return nil
}

func scoreForOverride(entries []AAIntelEntry, ov AAModelOverride) *float64 {
	return bestScore(entries, func(e AAIntelEntry) bool {
		return LabelMatchesModel(ov.Label, e.Label) || (ov.Slug != "" && strings.EqualFold(e.Slug, ov.Slug))
	})
}

func bestScore(entries []AAIntelEntry, match func(AAIntelEntry) bool) *float64 {
	var best *float64
	for _, entry := range entries {
		if !match(entry) {
			continue
		}
		if best == nil || entry.Score > *best {
			v := entry.Score
			best = &v
		}
	}
	return best
}
