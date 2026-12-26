// Package modelmap holds the canonical model identity table shared by all
// provider adapters. Keys are canonical DB model IDs; values are provider raw IDs
// that differ from the canonical spelling. Unmapped IDs are used verbatim and
// reported as mapping gaps for manual review.
package modelmap

// Aliases maps canonical model ID -> provider ID -> provider raw ID.
var Aliases = map[string]map[string]string{
	"deepseek-v4.1-flash-1214": {
		"opencode":   "deepseek-v4.1-flash",
		"opendesign": "deepseek-v4-1-flash",
	},
	"hy4.1-flash": {
		"opencode":   "hy4-flash",
		"openkodo":   "tencent/hy4.1-flash",
		"opendesign": "hy4-1-flash",
	},
	"minimax-m4": {
		"openkodo": "MiniMax-M4",
	},
	"deepseek-v4-pro": {
		"openkodo": "deepseek-v4-pro-0813",
	},
	"claude-haiku-5-5": {
		"openkodo":   "claude-haiku-5-5",
		"opendesign": "claude-haiku-5-5",
	},
	"deepseek-v4.1-flash-economy": {
		"opendesign": "deepseek-v4.1-flash-eco",
	},
	"kimi-k3.2-flash": {
		"opendesign": "kimi-k3-2-flash",
	},
}

var reverse map[string]string

func init() {
	reverse = make(map[string]string)
	for canonical, byProvider := range Aliases {
		for provider, raw := range byProvider {
			reverse[provider+":"+raw] = canonical
		}
	}
}

// Canonical returns the canonical model ID for a provider's raw ID, or rawID
// when no explicit alias exists.
func Canonical(provider, rawID string) string {
	if canonical, ok := reverse[provider+":"+rawID]; ok {
		return canonical
	}
	return rawID
}

// Raw returns the provider's raw ID for a canonical model ID, or canonicalID
// when no explicit alias exists.
func Raw(canonicalID, provider string) string {
	if raw, ok := Aliases[canonicalID][provider]; ok {
		return raw
	}
	return canonicalID
}

// IsMapped reports whether an explicit alias exists for (provider, rawID).
func IsMapped(provider, rawID string) bool {
	_, ok := reverse[provider+":"+rawID]
	return ok
}
