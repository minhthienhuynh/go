package routerplus_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/routerplus"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

func routerPlusPricingMarkdown() string {
	return `# Pricing

## RouterPlus Pass

A pass is a monthly allowance for DeepSeek V4.1 Flash 1214 (` + "`deepseek/deepseek-v4.1-flash-1214`" + `).

| | RouterPlus Pass | RouterPlus Pass Plus | RouterPlus Pass Max |
|---|---|---|---|
| Price a month | $5 | $10 | $50 |
| Usage a month | $125 | $260 | $1,500 |
| Requests at once | 5 | 10 | 20 |
| Requests a minute | 60 | 120 | 300 |
| Tokens a minute | 6M | 12M | 30M |

- Each request takes its list price from the allowance: $0.30 input, $0.006 cached input and
  $1.20 output per 1M tokens, at every hour.
- Unused allowance does not carry over to a renewal.
`
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func buildViaSource(markdown string, fetchedAt time.Time) (models.ProviderSyncData, error) {
	src := routerplus.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.RouterPlusPricingURL: []byte(markdown),
	}})
	return src.Build(context.Background(), fetchedAt)
}

func TestBuildRouterPlusPassProviderData(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	data, err := buildViaSource(routerPlusPricingMarkdown(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if data.Provider.ID != "routerplus" || data.Provider.Name != "RouterPlus" {
		t.Fatalf("provider = %+v, want routerplus/RouterPlus", data.Provider)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "rp-pass" {
		t.Fatalf("plans = %+v, want [rp-pass]", data.Plans)
	}
	plan := data.Plans[0]
	if plan.Name != "RouterPlus Pass" || plan.ProviderID != "routerplus" ||
		plan.MonthlyPriceUSD != 5 || plan.MonthlyCreditUSD != 125 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 125 {
		t.Fatalf("plan pricing/limits = %+v", plan)
	}
	if plan.Limit5hUSD != nil || plan.Limit5hPercent != nil ||
		plan.LimitWeeklyUSD != nil || plan.LimitWeeklyPercent != nil ||
		plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("plan window fields = %+v", plan)
	}

	if len(data.Models) != 1 {
		t.Fatalf("models = %+v, want one model", data.Models)
	}
	model := data.Models[0]
	if model.ID != "deepseek-v4.1-flash-1214" || model.Name != "DeepSeek V4.1 Flash 1214" ||
		model.Slug != "deepseek-v4-1-flash-1214" || !model.SupportsText ||
		model.SupportsVision || model.SupportsReasoning {
		t.Fatalf("model = %+v", model)
	}

	if len(data.Pricing) != 1 {
		t.Fatalf("pricing = %+v, want one row", data.Pricing)
	}
	pricing := data.Pricing[0]
	if pricing.ProviderID != "routerplus" || pricing.ModelID != "deepseek-v4.1-flash-1214" ||
		pricing.Tier != models.TierStandard || pricing.CacheWrite != nil ||
		!approxEqual(pricing.Input, 0.30) || !approxEqual(pricing.Output, 1.20) ||
		!approxEqual(pricing.CacheRead, 0.006) {
		t.Fatalf("pricing row = %+v", pricing)
	}

	if len(data.PlanModels) != 1 {
		t.Fatalf("plan models = %+v, want one row", data.PlanModels)
	}
	pm := data.PlanModels[0]
	if pm.PlanID != "rp-pass" || pm.ModelID != "deepseek-v4.1-flash-1214" || !approxEqual(pm.MonthlyCreditsUSD, 125) {
		t.Fatalf("plan model = %+v", pm)
	}
	if pm.EstPerMonth != nil || pm.EstPer5h != nil || pm.EstPerWeek != nil ||
		pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
		t.Fatalf("plan model must have nil native request estimates: %+v", pm)
	}
	if pm.SourceURL == nil || *pm.SourceURL != crawl.RouterPlusPricingURL {
		t.Fatalf("source_url = %v, want %s", pm.SourceURL, crawl.RouterPlusPricingURL)
	}
	if pm.FetchedAt == nil || !pm.FetchedAt.Equal(now) {
		t.Fatalf("fetched_at = %v, want %v", pm.FetchedAt, now)
	}
}

func TestRouterPlusSourceFetchSemantics(t *testing.T) {
	src := routerplus.New(testutil.FakeFetcher{})
	if src.ID() != "routerplus" || src.Authoritative() {
		t.Fatalf("source metadata: id=%q authoritative=%v", src.ID(), src.Authoritative())
	}

	failing := routerplus.New(testutil.FakeFetcher{Errs: map[string]error{crawl.RouterPlusPricingURL: errors.New("down")}})
	if _, err := failing.Build(context.Background(), time.Now().UTC()); err == nil {
		t.Fatal("expected error when fetch fails")
	}

	if _, err := buildViaSource("# empty", time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty markdown err = %v, want ErrEmptyCrawlResult", err)
	}

	cases := map[string]string{
		"missing section": strings.Replace(routerPlusPricingMarkdown(), "## RouterPlus Pass", "## Something Else", 1),
		"missing table": strings.Replace(routerPlusPricingMarkdown(),
			"| | RouterPlus Pass | RouterPlus Pass Plus | RouterPlus Pass Max |\n|---|---|---|---|\n| Price a month | $5 | $10 | $50 |\n| Usage a month | $125 | $260 | $1,500 |\n| Requests at once | 5 | 10 | 20 |\n| Requests a minute | 60 | 120 | 300 |\n| Tokens a minute | 6M | 12M | 30M |\n", "", 1),
		"missing price row": strings.Replace(routerPlusPricingMarkdown(), "| Price a month | $5 | $10 | $50 |\n", "", 1),
		"missing usage row": strings.Replace(routerPlusPricingMarkdown(), "| Usage a month | $125 | $260 | $1,500 |\n", "", 1),
		"non-leading price": strings.Replace(routerPlusPricingMarkdown(), "| Price a month | $5 |", "| Price a month | 5 |", 1),
		"non-leading usage": strings.Replace(routerPlusPricingMarkdown(), "| Usage a month | $125 |", "| Usage a month | 125 |", 1),
		"missing model id":  strings.Replace(routerPlusPricingMarkdown(), "(`deepseek/deepseek-v4.1-flash-1214`)", "", 1),
		"longer model id": strings.Replace(routerPlusPricingMarkdown(),
			"(`deepseek/deepseek-v4.1-flash-1214`)", "(`deepseek/deepseek-v4.1-flash-1214-fast`)", 1),
		"missing rates bullet": strings.Replace(routerPlusPricingMarkdown(),
			"- Each request takes its list price from the allowance: $0.30 input, $0.006 cached input and\n  $1.20 output per 1M tokens, at every hour.\n", "", 1),
		"malformed rates": strings.Replace(routerPlusPricingMarkdown(),
			"$0.30 input, $0.006 cached input and\n  $1.20 output", "$0.30 input and\n  $1.20 output", 1),
		"non-positive rate": strings.Replace(routerPlusPricingMarkdown(), "$0.30 input", "$0 input", 1),
	}
	for name, markdown := range cases {
		if markdown == routerPlusPricingMarkdown() {
			t.Fatalf("%s: fixture replacement did not change markdown", name)
		}
		if _, err := buildViaSource(markdown, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("%s err = %v, want ErrEmptyCrawlResult", name, err)
		}
	}
}
