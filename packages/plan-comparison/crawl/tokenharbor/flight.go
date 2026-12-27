package tokenharbor

import (
	"encoding/json"
	"regexp"
	"strings"
)

var flightPushRe = regexp.MustCompile(`self\.__next_f\.push\(\[\s*\d+\s*,\s*"`)

// flightCorpora decodes the RSC flight chunks embedded in SSR HTML into plain
// text corpora (plus raw fallbacks), mirroring the Command Code crawler.
func flightCorpora(htmlStr string) []string {
	var corpora []string
	var flightBuf strings.Builder

	locs := flightPushRe.FindAllStringIndex(htmlStr, -1)
	for _, loc := range locs {
		quoteStart := loc[1] - 1
		if quoteStart < 0 || quoteStart >= len(htmlStr) {
			continue
		}
		var chunk string
		dec := json.NewDecoder(strings.NewReader(htmlStr[quoteStart:]))
		if err := dec.Decode(&chunk); err == nil && chunk != "" {
			flightBuf.WriteString(chunk)
		}
	}
	if flightBuf.Len() > 0 {
		corpora = append(corpora, flightBuf.String())
	}
	if htmlStr != "" {
		corpora = append(corpora, htmlStr)
		if strings.Contains(htmlStr, `\"`) {
			unescaped := strings.ReplaceAll(htmlStr, `\"`, `"`)
			unescaped = strings.ReplaceAll(unescaped, `\\`, `\`)
			corpora = append(corpora, unescaped)
		}
	}
	return corpora
}

// extractJSONObjectAfter returns the first balanced JSON object that follows
// anchor and unmarshals into out. anchorIdx is where the search starts.
func extractJSONObjectAfter(corpus string, anchor string, out any) bool {
	from := 0
	for {
		idx := strings.Index(corpus[from:], anchor)
		if idx < 0 {
			return false
		}
		pos := from + idx
		if raw, ok := findEnclosingJSONObject(corpus, pos, 64); ok {
			if err := json.Unmarshal([]byte(raw), out); err == nil {
				return true
			}
		}
		from = pos + len(anchor)
	}
}

func findEnclosingJSONObject(s string, insideIdx, maxBack int) (string, bool) {
	minPos := insideIdx - maxBack
	if minPos < 0 {
		minPos = 0
	}
	for i := insideIdx; i >= minPos; i-- {
		if s[i] != '{' {
			continue
		}
		if rawObj, ok := balancedDelimiterSlice(s, i, '{', '}'); ok && i+len(rawObj) > insideIdx {
			return rawObj, true
		}
	}
	return "", false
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
