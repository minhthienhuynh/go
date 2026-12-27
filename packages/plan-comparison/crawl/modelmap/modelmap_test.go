package modelmap_test

import (
	"testing"

	"plancomparison/crawl/modelmap"
)

func TestCanonicalAndRawRoundTrip(t *testing.T) {
	cases := []struct{ canonical, provider, raw string }{
		{"deepseek-v4.1-flash-1214", "opencode", "deepseek-v4.1-flash"},
		{"deepseek-v4.1-flash-1214", "routerplus", "deepseek/deepseek-v4.1-flash-1214"},
		{"deepseek-v4.1-flash-1214-fast", "opencode", "deepseek-v4.1-flash-fast"},
		{"deepseek-v4.1-flash-1214-fast", "command-code", "deepseek-v4.1-flash-fast"},
		{"hy4.1-flash", "opencode", "hy4-flash"},
		{"minimax-m4", "openkodo", "MiniMax-M4"},
		{"hy4.1-flash", "openkodo", "tencent/hy4.1-flash"},
		{"deepseek-v4-pro", "openkodo", "deepseek-v4-pro-0813"},
		{"claude-haiku-5-5", "openkodo", "claude-haiku-5-5"},
		{"deepseek-v4.1-flash-economy", "opendesign", "deepseek-v4.1-flash-eco"},
		{"claude-haiku-5-5", "opendesign", "claude-haiku-5.5"},
	}
	for _, c := range cases {
		if got := modelmap.Canonical(c.provider, c.raw); got != c.canonical {
			t.Fatalf("Canonical(%q,%q) = %q, want %q", c.provider, c.raw, got, c.canonical)
		}
		if got := modelmap.Raw(c.canonical, c.provider); got != c.raw {
			t.Fatalf("Raw(%q,%q) = %q, want %q", c.canonical, c.provider, got, c.raw)
		}
		if !modelmap.IsMapped(c.provider, c.raw) {
			t.Fatalf("IsMapped(%q,%q) = false, want true", c.provider, c.raw)
		}
	}
}

func TestCanonicalAndRawIdentityForUnmapped(t *testing.T) {
	if got := modelmap.Canonical("openkodo", "mystery-model-2026"); got != "mystery-model-2026" {
		t.Fatalf("unmapped Canonical = %q", got)
	}
	if got := modelmap.Raw("mystery-model-2026", "openkodo"); got != "mystery-model-2026" {
		t.Fatalf("unmapped Raw = %q", got)
	}
	if modelmap.IsMapped("vercel", "mystery-model-2026") {
		t.Fatal("IsMapped for unknown raw ID = true")
	}
	if !modelmap.IsCanonical("deepseek-v4.1-flash-economy") {
		t.Fatal("known canonical ID reported as unknown")
	}
	if !modelmap.IsCanonical("kimi-k3.2-flash-eco") {
		t.Fatal("kimi-k3.2-flash-eco reported as unknown")
	}
	if got := modelmap.Canonical("opendesign", "kimi-k3.2-flash-eco"); got != "kimi-k3.2-flash-eco" {
		t.Fatalf("kimi eco canonical = %q", got)
	}
	if !modelmap.IsMapped("vercel", "kimi-k3") {
		t.Fatal("known canonical ID reported as unmapped")
	}
}

func TestAliasesHaveNoReverseCollisions(t *testing.T) {
	seen := map[string]string{}
	for canonical, byProvider := range modelmap.Aliases {
		for provider, raw := range byProvider {
			key := provider + ":" + raw
			if prev, ok := seen[key]; ok {
				t.Fatalf("reverse collision %s: %q and %q", key, prev, canonical)
			}
			seen[key] = canonical
		}
	}
}
