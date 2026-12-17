package commandcode

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	flightRowRefRe  = regexp.MustCompile(`^\$[^:]*:props:rows:(\d+)(?::(.+))?$`)
	flightPropRefRe = regexp.MustCompile(`^\$[^:]*:props:(.+)$`)
	flightPushRe    = regexp.MustCompile(`self\.__next_f\.push\(\[\s*\d+\s*,\s*"`)
)

func extractCommandCodeCorpora(htmlStr string) []string {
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
func extractCommandCodeCatalog(corpora []string) []ccModelItem {
	const key = `"models"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			pos := from + idx + len(key)
			pos = skipJSONSepAndColon(corpus, pos)
			if pos >= 0 && pos < len(corpus) && corpus[pos] == '[' {
				if rawArr, ok := balancedDelimiterSlice(corpus, pos, '[', ']'); ok {
					if items, ok := decodeCommandCodeCatalog(rawArr); ok && len(items) > 0 && hasCatalogShape(items) {
						return items
					}
				}
			}
			from += idx + len(key)
		}
	}
	return nil
}
func decodeCommandCodeCatalog(rawArr string) ([]ccModelItem, bool) {
	var rawItems []json.RawMessage
	if err := json.Unmarshal([]byte(rawArr), &rawItems); err != nil {
		return nil, false
	}
	itemsAny := make([]any, len(rawItems))
	for i, raw := range rawItems {
		if err := json.Unmarshal(raw, &itemsAny[i]); err != nil {
			return nil, false
		}
	}
	props := map[string]any{"models": itemsAny}
	for i := range itemsAny {
		itemsAny[i] = resolveFlightPropRefs(itemsAny[i], props, 0)
	}
	resolved, err := json.Marshal(itemsAny)
	if err != nil {
		return nil, false
	}
	var items []ccModelItem
	if err := json.Unmarshal(resolved, &items); err != nil {
		return nil, false
	}
	return items, true
}

func resolveFlightPropRefs(val any, props map[string]any, depth int) any {
	if depth > ccMaxFlightRefDepth {
		return val
	}
	switch v := val.(type) {
	case string:
		m := flightPropRefRe.FindStringSubmatch(v)
		if m == nil {
			return v
		}
		var node any = props
		for _, seg := range strings.Split(m[1], ":") {
			switch typed := node.(type) {
			case map[string]any:
				next, ok := typed[seg]
				if !ok {
					return nil
				}
				node = next
			case []any:
				idx, err := strconv.Atoi(seg)
				if err != nil || idx < 0 || idx >= len(typed) {
					return nil
				}
				node = typed[idx]
			default:
				return nil
			}
		}
		return resolveFlightPropRefs(node, props, depth+1)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = resolveFlightPropRefs(item, props, depth)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = resolveFlightPropRefs(item, props, depth)
		}
		return out
	default:
		return val
	}
}

func hasCatalogShape(items []ccModelItem) bool {
	for _, it := range items {
		if it.ID != "" && it.Name != "" && (len(it.Tiers) > 0 || it.MinPlanName != "" || it.Vendor != "") {
			return true
		}
	}
	return false
}
func skipJSONSepAndColon(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	if pos >= len(s) || s[pos] != ':' {
		return -1
	}
	pos++
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\n' || s[pos] == '\r') {
		pos++
	}
	return pos
}
func extractGoatEstimatesTable(corpora []string) (ccGoatTable, bool) {
	const key = `"fiveHourFraction"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			absIdx := from + idx
			if objRaw, ok := findEnclosingJSONObject(corpus, absIdx, 1<<20); ok {
				var table ccGoatTable
				if err := json.Unmarshal([]byte(objRaw), &table); err == nil && len(table.Rows) > 0 {
					return table, true
				}
			}
			from = absIdx + len(key)
		}
	}
	return ccGoatTable{}, false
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
func decodeGoatRowsWithRefs(rawRows []json.RawMessage) []ccGoatRow {
	parsed := make([]any, len(rawRows))
	for i, raw := range rawRows {
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			parsed[i] = v
		}
	}

	out := make([]ccGoatRow, 0, len(parsed))
	for i := range parsed {
		resolved := resolveFlightRefs(parsed[i], parsed, 0)
		b, err := json.Marshal(resolved)
		if err != nil {
			continue
		}
		var row ccGoatRow
		if err := json.Unmarshal(b, &row); err == nil && strings.TrimSpace(row.Name) != "" {
			out = append(out, row)
		}
	}
	return out
}
func resolveFlightRefs(val any, rows []any, depth int) any {
	if depth > ccMaxFlightRefDepth {
		return val
	}
	switch v := val.(type) {
	case string:
		if m := flightRowRefRe.FindStringSubmatch(v); m != nil {
			idx, err := strconv.Atoi(m[1])
			if err != nil || idx < 0 || idx >= len(rows) {
				return nil
			}
			target := rows[idx]
			if m[2] != "" {
				for _, seg := range strings.Split(m[2], ":") {
					target = stepFlightField(target, rows, seg, depth+1)
					if target == nil {
						return nil
					}
				}
			}
			return resolveFlightRefs(target, rows, depth+1)
		}
		return v
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = resolveFlightRefs(item, rows, depth)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = resolveFlightRefs(item, rows, depth)
		}
		return out
	default:
		return val
	}
}
func stepFlightField(node any, rows []any, seg string, depth int) any {
	node = resolveFlightRefs(node, rows, depth)
	switch typed := node.(type) {
	case map[string]any:
		return typed[seg]
	case []any:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(typed) {
			return nil
		}
		return typed[idx]
	default:
		return nil
	}
}
func extractOlderModelRows(corpora []string) []ccOlderModelRow {
	const key = `"older-models"`
	for _, corpus := range corpora {
		from := 0
		for {
			idx := strings.Index(corpus[from:], key)
			if idx < 0 {
				break
			}
			absIdx := from + idx
			if objRaw, ok := findEnclosingJSONObject(corpus, absIdx, 4096); ok {
				var block struct {
					ID       string            `json:"id"`
					Children []json.RawMessage `json:"children"`
				}
				if err := json.Unmarshal([]byte(objRaw), &block); err == nil && block.ID == "older-models" {
					if rows := findRowsInFlightChildren(block.Children); len(rows) > 0 {
						return rows
					}
				}
			}
			from = absIdx + len(key)
		}
	}
	return nil
}
func findRowsInFlightChildren(children []json.RawMessage) []ccOlderModelRow {
	for _, child := range children {
		b := bytes.TrimSpace(child)
		if len(b) == 0 {
			continue
		}
		if b[0] == '{' {
			var holder struct {
				Rows     []ccOlderModelRow `json:"rows"`
				Children []json.RawMessage `json:"children"`
			}
			if err := json.Unmarshal(b, &holder); err == nil {
				if len(holder.Rows) > 0 {
					return holder.Rows
				}
				if len(holder.Children) > 0 {
					if rows := findRowsInFlightChildren(holder.Children); len(rows) > 0 {
						return rows
					}
				}
			}
		} else if b[0] == '[' {
			var nested []json.RawMessage
			if err := json.Unmarshal(b, &nested); err == nil {
				if rows := findRowsInFlightChildren(nested); len(rows) > 0 {
					return rows
				}
			}
		}
	}
	return nil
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
