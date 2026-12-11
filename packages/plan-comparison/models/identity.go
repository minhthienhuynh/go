package models

import (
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
