package commandcode

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/internal/testutil"
)

func TestRound3(t *testing.T) {
	if got := round3(153846.153846); got != 154000 {
		t.Fatalf("round3(153846.153846) = %v, want 154000", got)
	}
	if got := round3(1157.5); got != 1160 {
		t.Fatalf("round3(1157.5) = %v, want 1160", got)
	}
	if got := round3(216500); got != 217000 {
		t.Fatalf("round3(216500) = %v, want 217000 (JS toPrecision(3))", got)
	}
	if got := round3(21650); got != 21700 {
		t.Fatalf("round3(21650) = %v, want 21700", got)
	}
	if got := round3(108500); got != 109000 {
		t.Fatalf("round3(108500) = %v, want 109000", got)
	}
	if got := round3(108250); got != 108000 {
		t.Fatalf("round3(108250) = %v, want 108000", got)
	}
	if got := round3(2315); got != 2320 {
		t.Fatalf("round3(2315) = %v, want 2320", got)
	}
	if got := round3(0); got != 0 {
		t.Fatalf("round3(0) = %v, want 0", got)
	}
}

type fakeFetcher struct {
	bodies map[string][]byte
	errs   map[string]error
}

func (f fakeFetcher) Get(_ context.Context, url string) ([]byte, error) {
	if err := f.errs[url]; err != nil {
		return nil, err
	}
	return f.bodies[url], nil
}

func TestCommandCodeSourceFetchSemantics(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	flight := `5:["$","$L10",null,{"models":[` +
		`{"id":"zhipuai/glm-5.3","slug":"glm-5.3","name":"GLM-5.3","vendor":"Z.AI","minPlanName":"Go","contextWindow":200000,"caps":{"text":true,"vision":true,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":39.0,"deal":"$undefined","tiers":[{"rates":{"input":0.5,"output":2.0,"cacheRead":0.05}}],"timeOfDay":"$undefined"}` +
		`]}]` + "\n" +
		`6:["$","$L11",null,{"rows":[` +
		`{"name":"GLM-5.3","budgetUsd":8,"rates":{"inputCost":0.5,"outputCost":2.0,"cacheReadCost":0.05},"shape":{"inputTokens":800,"outputTokens":150,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
	escaped := strings.ReplaceAll(strings.ReplaceAll(flight, `"`, `\"`), "\n", `\n`)
	html := `<html><script>self.__next_f.push([1,"` + escaped + `"])</script></html>`

	src := New(testutil.FakeFetcher{Bodies: map[string][]byte{crawl.CommandCodeGoURL: []byte(html)}})
	data, err := src.Build(context.Background(), now)
	if err != nil {
		t.Fatalf("Build unexpected error: %v", err)
	}
	if len(data.Models) != 1 || data.Models[0].ID != "glm-5.3" {
		t.Fatalf("models = %+v, want [glm-5.3]", data.Models)
	}

	failing := New(testutil.FakeFetcher{Errs: map[string]error{crawl.CommandCodeGoURL: errors.New("page down")}})
	if _, err := failing.Build(context.Background(), now); err == nil {
		t.Fatal("expected error when Command Code page fetch fails")
	}
}
