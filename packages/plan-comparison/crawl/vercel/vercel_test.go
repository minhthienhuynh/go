package vercel_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	"plancomparison/crawl/vercel"
	"plancomparison/internal/testutil"
	"plancomparison/models"
)

func vercelTokenPassMarkdown() string {
	return `# Vercel Token Pass

## Plans and multipliers

| Model | Token Pass ($5/month) | Token Pass Plus ($20/month) |
| --- | --- | --- |
| GLM 5.3 | $100 | $200 |
| GLM 5.4 | $75 | $150 |
| DeepSeek V4.1 Flash (including 1017 / 1214) | $50 | $100 |
| Kimi K3 / Kimi K3.1 Pro | $25 | $50 |
| Amazon Ergo 1.0 | $25 | $50 |
| GLM 5.3 Flash | $25 | $50 |

## Featured models and providers

| Model | Model ID |
| --- | --- |
| Kimi K3 | ` + "`moonshotai/kimi-k3`" + ` |
| Kimi K3.1 Pro | ` + "`moonshotai/kimi-k3.1-pro`" + ` |
| GLM 5.3 | ` + "`zai/glm-5.3`" + ` |
| GLM 5.3 Flash | ` + "`zai/glm-5.3-flash`" + ` |
| GLM 5.4 | ` + "`zai/glm-5.4`" + ` |
| DeepSeek V4.1 Flash | ` + "`deepseek/deepseek-v4.1-flash`" + ` |
| DeepSeek V4.1 Flash 1017 | ` + "`deepseek/deepseek-v4.1-flash-1017`" + ` |
| DeepSeek V4.1 Flash 1214 | ` + "`deepseek/deepseek-v4.1-flash-1214`" + ` |
| Amazon Ergo 1.0 | ` + "`amazon/ergo-1.0`" + ` |

### List price

| Model | Input | Cached input | Output |
| --- | --- | --- | --- |
| Kimi K3 | $3.00 | $0.30 | $15.00 |
| Kimi K3.1 Pro | $2.00 | $0.20 | $10.00 |
| GLM 5.3 | $1.40 | $0.26 | $4.40 |
| GLM 5.3 Flash | $0.15 | $0.03 | $0.50 |
| GLM 5.4 | $1.20 | $0.22 | $4.00 |
| DeepSeek V4.1 Flash | $0.15 | $0.003 | $0.60 |
| DeepSeek V4.1 Flash 1017 | $0.15 | $0.003 | $0.60 |
| DeepSeek V4.1 Flash 1214 | $0.15 | $0.003 | $0.60 |
| Amazon Ergo 1.0 | $1.00 | $0.03 | $3.00 |
`
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func buildViaSource(markdown string, fetchedAt time.Time) (models.ProviderSyncData, error) {
	src := vercel.New(testutil.FakeFetcher{Bodies: map[string][]byte{
		crawl.VercelTokenPassURL: []byte(markdown),
	}})
	return src.Build(context.Background(), fetchedAt)
}

func TestBuildVercelTokenPassProviderData(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	data, err := buildViaSource(vercelTokenPassMarkdown(), now)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if data.Provider.ID != "vercel" || data.Provider.Name != "Vercel" {
		t.Fatalf("provider = %+v, want vercel/Vercel", data.Provider)
	}
	if len(data.Plans) != 1 || data.Plans[0].ID != "vc-pass" {
		t.Fatalf("plans = %+v, want [vc-pass]", data.Plans)
	}
	plan := data.Plans[0]
	if plan.Name != "Vercel Token Pass" || plan.MonthlyPriceUSD != 5 || plan.MonthlyCreditUSD != 100 || !plan.HasAPIAccess || plan.LimitMonthlyUSD != 100 {
		t.Fatalf("plan pricing/limits = %+v", plan)
	}
	if plan.Limit5hPercent == nil || *plan.Limit5hPercent != 20 || plan.Limit5hUSD != nil ||
		plan.LimitWeeklyUSD != nil || plan.LimitWeeklyPercent != nil ||
		plan.LimitMonthlyPercent == nil || *plan.LimitMonthlyPercent != 100 {
		t.Fatalf("plan window fields = %+v", plan)
	}

	wantModels := map[string]bool{
		"kimi-k3":                  true,
		"kimi-k3.1-pro":            true,
		"glm-5.3":                  true,
		"glm-5.3-flash":            true,
		"glm-5.4":                  true,
		"deepseek-v4.1-flash-1214": true,
		"ergo-1.0":                 true,
	}
	if len(data.Models) != len(wantModels) {
		t.Fatalf("models = %d, want %d: %+v", len(data.Models), len(wantModels), data.Models)
	}
	byID := map[string]models.AIModel{}
	for _, m := range data.Models {
		if !wantModels[m.ID] {
			t.Fatalf("unexpected model %q", m.ID)
		}
		byID[m.ID] = m
	}
	if got := byID["deepseek-v4.1-flash-1214"].Slug; got != "deepseek-v4-1-flash-1214" {
		t.Fatalf("1214 slug = %q, want deepseek-v4-1-flash-1214", got)
	}
	wantOrder := []string{"glm-5.3", "deepseek-v4.1-flash-1214", "glm-5.4", "kimi-k3", "kimi-k3.1-pro", "glm-5.3-flash", "ergo-1.0"}
	for i, id := range wantOrder {
		if data.Models[i].ID != id {
			t.Fatalf("data.Models[%d].ID = %q, want %q", i, data.Models[i].ID, id)
		}
	}
	if !byID["glm-5.3"].SupportsText || byID["glm-5.3"].SupportsVision || byID["glm-5.3"].SupportsReasoning {
		t.Fatalf("unexpected Vercel model capabilities: %+v", byID["glm-5.3"])
	}

	if len(data.Pricing) != 7 {
		t.Fatalf("pricing rows = %d, want 7: %+v", len(data.Pricing), data.Pricing)
	}
	for _, p := range data.Pricing {
		if !wantModels[p.ModelID] {
			t.Fatalf("unexpected non-7-model pricing row: %+v", p)
		}
	}
	pricingByID := map[string]models.ModelPricing{}
	for _, p := range data.Pricing {
		if p.ProviderID != "vercel" || p.Tier != models.TierStandard || p.CacheWrite != nil {
			t.Fatalf("unexpected pricing row metadata: %+v", p)
		}
		pricingByID[p.ModelID] = p
	}
	checks := map[string][3]float64{
		"glm-5.3":                  {1.40, 4.40, 0.26},
		"kimi-k3":                  {3.00, 15.00, 0.30},
		"deepseek-v4.1-flash-1214": {0.15, 0.60, 0.003},
		"glm-5.4":                  {1.20, 4.00, 0.22},
		"ergo-1.0":                 {1.00, 3.00, 0.03},
	}
	for id, want := range checks {
		p, ok := pricingByID[id]
		if !ok {
			t.Fatalf("missing pricing for %q", id)
		}
		if !approxEqual(p.Input, want[0]) || !approxEqual(p.Output, want[1]) || !approxEqual(p.CacheRead, want[2]) {
			t.Fatalf("%s pricing = %+v, want %v", id, p, want)
		}
	}

	if len(data.PlanModels) != 7 {
		t.Fatalf("plan models = %d, want 7: %+v", len(data.PlanModels), data.PlanModels)
	}
	wantCredits := map[string]float64{
		"kimi-k3":                  25,
		"kimi-k3.1-pro":            25,
		"glm-5.3":                  100,
		"glm-5.3-flash":            25,
		"glm-5.4":                  75,
		"deepseek-v4.1-flash-1214": 50,
		"ergo-1.0":                 25,
	}
	for _, pm := range data.PlanModels {
		if pm.PlanID != "vc-pass" {
			t.Fatalf("estimate plan = %q, want vc-pass", pm.PlanID)
		}
		if want, ok := wantCredits[pm.ModelID]; !ok || !approxEqual(pm.MonthlyCreditsUSD, want) {
			t.Fatalf("%s credits = %v, want %v", pm.ModelID, pm.MonthlyCreditsUSD, wantCredits[pm.ModelID])
		}
		if pm.EstPerMonth != nil || pm.EstPer5h != nil || pm.EstPerWeek != nil ||
			pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
			t.Fatalf("%s must have nil native request estimates: %+v", pm.ModelID, pm)
		}
		if pm.SourceURL == nil || *pm.SourceURL != crawl.VercelTokenPassURL {
			t.Fatalf("%s source_url = %v, want %s", pm.ModelID, pm.SourceURL, crawl.VercelTokenPassURL)
		}
		if pm.FetchedAt == nil || !pm.FetchedAt.Equal(now) {
			t.Fatalf("%s fetched_at = %v, want %v", pm.ModelID, pm.FetchedAt, now)
		}
	}
}

func TestVercelSourceFetchSemantics(t *testing.T) {
	src := vercel.New(testutil.FakeFetcher{})
	if src.ID() != "vercel" || src.Authoritative() {
		t.Fatalf("source metadata: id=%q authoritative=%v", src.ID(), src.Authoritative())
	}

	failing := vercel.New(testutil.FakeFetcher{Errs: map[string]error{crawl.VercelTokenPassURL: errors.New("down")}})
	if _, err := failing.Build(context.Background(), time.Now().UTC()); err == nil {
		t.Fatal("expected error when fetch fails")
	}

	if _, err := buildViaSource("# empty", time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("empty markdown err = %v, want ErrEmptyCrawlResult", err)
	}

	missingPrice := vercelTokenPassMarkdown()
	missingPrice = missingPrice[:len(missingPrice)-len("| Amazon Ergo 1.0 | $1.00 | $0.03 | $3.00 |\n")]
	if _, err := buildViaSource(missingPrice, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing price err = %v, want ErrEmptyCrawlResult", err)
	}

	missingMultiplier := strings.Replace(vercelTokenPassMarkdown(), "| GLM 5.3 Flash | $25 | $50 |\n", "", 1)
	if missingMultiplier == vercelTokenPassMarkdown() {
		t.Fatal("test fixture: missing multiplier row was not removed")
	}
	if _, err := buildViaSource(missingMultiplier, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing multiplier err = %v, want ErrEmptyCrawlResult", err)
	}

	missingMultiplierTable := strings.Replace(vercelTokenPassMarkdown(), "## Plans and multipliers", "## Plans and multipliers (removed)", 1)
	missingMultiplierTable = strings.Replace(missingMultiplierTable,
		"| Model | Token Pass ($5/month) | Token Pass Plus ($20/month) |\n| --- | --- | --- |\n", "", 1)
	if _, err := buildViaSource(missingMultiplierTable, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing multiplier table err = %v, want ErrEmptyCrawlResult", err)
	}

	missingFeaturedTable := strings.Replace(vercelTokenPassMarkdown(), "## Featured models and providers", "## Featured models and providers (removed)", 1)
	missingFeaturedTable = strings.Replace(missingFeaturedTable,
		"| Model | Model ID |\n| --- | --- |\n", "", 1)
	if _, err := buildViaSource(missingFeaturedTable, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing featured table err = %v, want ErrEmptyCrawlResult", err)
	}

	unmatchedFeatured := strings.Replace(vercelTokenPassMarkdown(),
		"| Amazon Ergo 1.0 | `amazon/ergo-1.0` |\n",
		"| Amazon Ergo 1.0 | `amazon/ergo-1.0` |\n| Mystery Model | `mystery/model` |\n", 1)
	unmatchedFeatured = strings.Replace(unmatchedFeatured,
		"| Amazon Ergo 1.0 | $1.00 | $0.03 | $3.00 |\n",
		"| Amazon Ergo 1.0 | $1.00 | $0.03 | $3.00 |\n| Mystery Model | $1.00 | $0.10 | $2.00 |\n", 1)
	if _, err := buildViaSource(unmatchedFeatured, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("unmatched featured model err = %v, want ErrEmptyCrawlResult", err)
	}

	missingOneOfSeven := strings.Replace(vercelTokenPassMarkdown(), "| GLM 5.4 | `zai/glm-5.4` |\n", "", 1)
	if missingOneOfSeven == vercelTokenPassMarkdown() {
		t.Fatal("test fixture: missing GLM 5.4 featured row was not applied")
	}
	if _, err := buildViaSource(missingOneOfSeven, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("missing GLM 5.4 featured err = %v, want ErrEmptyCrawlResult", err)
	}

	malformedFeatured := strings.Replace(vercelTokenPassMarkdown(),
		"| Kimi K3.1 Pro | `moonshotai/kimi-k3.1-pro` |\n",
		"| Kimi K3.1 Pro |\n", 1)
	if malformedFeatured == vercelTokenPassMarkdown() {
		t.Fatal("test fixture: malformed featured row was not applied")
	}
	if _, err := buildViaSource(malformedFeatured, time.Now().UTC()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("malformed featured row err = %v, want ErrEmptyCrawlResult", err)
	}
}

func vercelTokenPassMarkdownWithGLM54() string {
	return strings.Replace(vercelTokenPassMarkdown(),
		"| DeepSeek V4.1 Flash (including 1017 / 1214) | $50 | $100 |\n",
		"| DeepSeek V4.1 Flash (including 1017 / 1214) | $50 off-peak ($100 at on-peak rates) | $100 off-peak ($200 at on-peak rates) |\n", 1)
}

func TestBuildVercelTokenPassGLM54AndOffPeakCell(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	data, err := buildViaSource(vercelTokenPassMarkdownWithGLM54(), now)
	if err != nil {
		t.Fatalf("Build with GLM 5.4 and off-peak annotation: %v", err)
	}

	if len(data.Models) != 7 || len(data.Pricing) != 7 || len(data.PlanModels) != 7 {
		t.Fatalf("counts = models:%d pricing:%d planModels:%d, want 7 each", len(data.Models), len(data.Pricing), len(data.PlanModels))
	}

	wantCredits := map[string]float64{
		"kimi-k3":                  25,
		"kimi-k3.1-pro":            25,
		"glm-5.3":                  100,
		"glm-5.3-flash":            25,
		"glm-5.4":                  75,
		"deepseek-v4.1-flash-1214": 50,
		"ergo-1.0":                 25,
	}
	for _, pm := range data.PlanModels {
		want, ok := wantCredits[pm.ModelID]
		if !ok || !approxEqual(pm.MonthlyCreditsUSD, want) {
			t.Fatalf("%s credits = %v, want %v", pm.ModelID, pm.MonthlyCreditsUSD, want)
		}
	}

	var glmPricing *models.ModelPricing
	for i := range data.Pricing {
		p := &data.Pricing[i]
		if p.ModelID == "glm-5.4" {
			glmPricing = p
			break
		}
	}
	if glmPricing == nil || !approxEqual(glmPricing.Input, 1.20) || !approxEqual(glmPricing.Output, 4.00) || !approxEqual(glmPricing.CacheRead, 0.22) {
		t.Fatalf("glm-5.4 pricing = %+v, want input 1.2 output 4 cache 0.22", glmPricing)
	}

	// Credit cell without a leading "$<amount>" token must still fail closed.
	badCell := strings.Replace(vercelTokenPassMarkdownWithGLM54(),
		"| GLM 5.4 | $75 | $150 |\n", "| GLM 5.4 | off-peak $75 |\n", 1)
	if badCell == vercelTokenPassMarkdownWithGLM54() {
		t.Fatal("test fixture: bad credit cell was not applied")
	}
	if _, err := buildViaSource(badCell, now); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
		t.Fatalf("non-leading dollar credit err = %v, want ErrEmptyCrawlResult", err)
	}
}
