package models_test

import (
	"slices"
	"testing"

	"plancomparison/models"
)

func TestBareLowerIDAndBaseModelCandidates(t *testing.T) {
	if got := models.BareLowerID("Qwen/Qwen3.8-Flash"); got != "qwen3.8-flash" {
		t.Fatalf("BareLowerID(Qwen/Qwen3.8-Flash) = %q, want qwen3.8-flash", got)
	}
	if got := models.BareLowerID("  gpt-6-luna  "); got != "gpt-6-luna" {
		t.Fatalf("BareLowerID(gpt-6-luna) = %q, want gpt-6-luna", got)
	}

	if got := models.BaseModelCandidates("qwen3.8-flash"); len(got) != 0 {
		t.Fatalf("BaseModelCandidates(qwen3.8-flash) = %v, want empty (must not strip -flash)", got)
	}
	for _, tc := range []struct {
		id   string
		want string
	}{
		{"glm-5.3-flashx", "glm-5.3-flash"},
		{"hy4-preview", "hy4"},
		{"deepseek-v4.1-flash-fast", "deepseek-v4.1-flash"},
		{"qwen3.8-max-0902", "qwen3.8-max"},
		{"minimax-m4-highspeed", "minimax-m4"},
	} {
		got := models.BaseModelCandidates(tc.id)
		if !slices.Contains(got, tc.want) {
			t.Fatalf("BaseModelCandidates(%q) = %v, want slice containing %q", tc.id, got, tc.want)
		}
	}
}

func TestSlugFromCanonicalID(t *testing.T) {
	cases := map[string]string{
		"deepseek-v4.1-flash-1017": "deepseek-v4-1-flash-1017",
		"glm-5.3-flash":            "glm-5-3-flash",
		"gpt-6-luna":               "gpt-6-luna",
	}
	for in, want := range cases {
		if got := models.SlugFromCanonicalID(in); got != want {
			t.Fatalf("SlugFromCanonicalID(%q) = %q, want %q", in, got, want)
		}
	}
}
