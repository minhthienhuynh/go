package models

import (
	"math"
	"regexp"
	"strings"
)

var (
	nonAlnumRunRe   = regexp.MustCompile(`[^a-z0-9]+`)
	parentheticalRe = regexp.MustCompile(`\([^)]*\)`)
)

// NormalizeName lowercases a model name and collapses non-alphanumeric runs to single spaces.
func NormalizeName(name string) string {
	return strings.TrimSpace(nonAlnumRunRe.ReplaceAllString(strings.ToLower(name), " "))
}

// MatchName strips parenthetical qualifiers before normalizing for cross-source joins.
func MatchName(name string) string {
	return NormalizeName(parentheticalRe.ReplaceAllString(name, " "))
}

// BareLowerID extracts the prefixless, trimmed lowercase model ID from a raw
// identifier (for example "Qwen/Qwen3.8-Flash" -> "qwen3.8-flash").
func BareLowerID(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		s = strings.TrimSpace(s[idx+1:])
	}
	return strings.ToLower(s)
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

var releaseDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// NormalizeReleaseDate trims and validates a YYYY-MM-DD release date, returning nil when invalid.
func NormalizeReleaseDate(s *string) *string {
	trimmed := trimmedStringPtr(s)
	if trimmed == nil || len(*trimmed) < 10 {
		return nil
	}
	date := (*trimmed)[:10]
	if !releaseDateRe.MatchString(date) {
		return nil
	}
	return &date
}

func trimmedStringPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// Int64PtrFromFloatPtr converts a finite float64 pointer to an int64 pointer, else nil.
func Int64PtrFromFloatPtr(f *float64) *int64 {
	if f == nil || math.IsNaN(*f) || math.IsInf(*f, 0) {
		return nil
	}
	v := int64(*f)
	return &v
}

// SlugFromCanonicalID returns the hyphenated slug form of a canonical bare ID.
func SlugFromCanonicalID(bareID string) string {
	return strings.ReplaceAll(strings.ToLower(bareID), ".", "-")
}
