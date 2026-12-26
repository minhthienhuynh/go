// Package modelmap holds the canonical model identity table shared by all
// provider adapters. Keys are canonical DB model IDs; values are provider raw IDs
// that differ from the canonical spelling. Unmapped IDs are used verbatim and
// reported as mapping gaps for manual review.
package modelmap

// Aliases maps canonical model ID -> provider ID -> provider raw ID.
var Aliases = map[string]map[string]string{
	"deepseek-v4.1-flash-1214": {
		"opencode": "deepseek-v4.1-flash",
	},
	"hy4.1-flash": {
		"opencode": "hy4-flash",
		"openkodo": "tencent/hy4.1-flash",
	},
	"minimax-m4": {
		"openkodo": "MiniMax-M4",
	},
	"deepseek-v4-pro": {
		"openkodo": "deepseek-v4-pro-0813",
	},
	"claude-haiku-5-5": {
		"opendesign": "claude-haiku-5.5",
	},
	"deepseek-v4.1-flash-economy": {
		"opendesign": "deepseek-v4.1-flash-eco",
	},
}

// CanonicalIDs is the set of known canonical model IDs. Raw IDs outside this
// set and without an explicit alias are reported as mapping gaps.
var CanonicalIDs = map[string]struct{}{
	"claude-haiku-5-5":                 {},
	"claude-sonnet-5-5":                {},
	"claude-sonnet-5-6":                {},
	"deepseek-v4.1-flash":              {},
	"deepseek-v4.1-flash-1017":         {},
	"deepseek-v4.1-flash-1214":         {},
	"deepseek-v4.1-flash-economy":      {},
	"deepseek-v4.1-flash-economy-1214": {},
	"deepseek-v4.1-flash-fast":         {},
	"deepseek-v4.1-flash-ultrafast":    {},
	"deepseek-v4-flash":                {},
	"deepseek-v4-flash-fast":           {},
	"deepseek-v4-flash-vision-exp":     {},
	"deepseek-v4-pro":                  {},
	"ergo-1.0":                         {},
	"gemini-3.7-flash":                 {},
	"gemini-3.8-flash":                 {},
	"gemini-4-argon":                   {},
	"gemini-helium":                    {},
	"glm-5":                            {},
	"glm-5.1":                          {},
	"glm-5.2":                          {},
	"glm-5.2-fast":                     {},
	"glm-5.3":                          {},
	"glm-5.3-fast":                     {},
	"glm-5.3-flash":                    {},
	"glm-5.3-flashx":                   {},
	"glm-5.4":                          {},
	"gpt-5.6-luna":                     {},
	"gpt-5.6-sol":                      {},
	"gpt-6-luna":                       {},
	"grok-4.5":                         {},
	"grok-4.6":                         {},
	"grok-4.7":                         {},
	"hy3-paid":                         {},
	"hy4":                              {},
	"hy4.1-flash":                      {},
	"hy4-flash":                        {},
	"hy4-preview":                      {},
	"inkling":                          {},
	"inkling-2-mini":                   {},
	"inkling-2-small":                  {},
	"inkling-small":                    {},
	"kimi-k2.5":                        {},
	"kimi-k2.6":                        {},
	"kimi-k2.7-code":                   {},
	"kimi-k2.7-code-highspeed":         {},
	"kimi-k3":                          {},
	"kimi-k3.1-pro":                    {},
	"kimi-k3.1-pro-fast":               {},
	"kimi-k3.2-flash":                  {},
	"ling-3.1-flash":                   {},
	"ling-3.1-flash-1019":              {},
	"longcat-2.0":                      {},
	"longcat-2.5":                      {},
	"mimo-v2.6-flash":                  {},
	"mimo-v2.6-pro":                    {},
	"mimo-v2.6-pro-ultraspeed":         {},
	"minimax-m2.5":                     {},
	"minimax-m2.7":                     {},
	"minimax-m3":                       {},
	"minimax-m3.1-flash":               {},
	"minimax-m4":                       {},
	"mistral-5-flash":                  {},
	"mistral-5-nano":                   {},
	"mistral-large-4":                  {},
	"muse-ember":                       {},
	"muse-ember-1.1":                   {},
	"muse-spark-1.2":                   {},
	"muse-spark-1.3":                   {},
	"muse-spark-open":                  {},
	"nemotron-3.5-super-vl":            {},
	"nemotron-3-ultra-550b-a55b":       {},
	"ornith-1.5-122b":                  {},
	"qwen3.6-max-preview":              {},
	"qwen3.6-plus":                     {},
	"qwen3.7-flash":                    {},
	"qwen3.7-max":                      {},
	"qwen3.7-plus":                     {},
	"qwen3.8-27b":                      {},
	"qwen3.8-flash":                    {},
	"qwen3.8-max":                      {},
	"qwen3.8-max-0902":                 {},
	"qwen3.8-max-prime":                {},
	"qwen3.8-omni-flash":               {},
	"qwen4-35b-a3b":                    {},
	"qwen4-max":                        {},
	"step-3.5-flash":                   {},
	"step-3.7-flash":                   {},
	"step-5":                           {},
	"subq-savant-1.4":                  {},
	"subq-savant-1.5":                  {},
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

// IsCanonical reports whether id is a known canonical model ID.
func IsCanonical(id string) bool {
	_, ok := CanonicalIDs[id]
	return ok
}

// IsMapped reports whether rawID is a known canonical model ID or has an
// explicit alias for provider.
func IsMapped(provider, rawID string) bool {
	if IsCanonical(rawID) {
		return true
	}
	_, ok := reverse[provider+":"+rawID]
	return ok
}
