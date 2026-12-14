package plancomparison_test

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	plancomparison "plancomparison"
	"plancomparison/crawl"
	"plancomparison/models"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newAppWithPackage(t, plancomparison.New(), with...)
}

func newAppWithPackage(t testing.TB, pkg *plancomparison.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "sqlite::memory:"
	}

	opts := []laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_DEBUG":         "true",
			"CACHE_STORE":       "memory",
			"DATABASE_URL":      dsn,
			"OTEL_SDK_DISABLED": "true",
			"SESSION_DRIVER":    "memory",
		}),
		laraveltest.RefreshDatabase,
	}
	opts = append(opts, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver, postgres.Driver},
		Packages: []laravel.Package{pkg},
		Views: fstest.MapFS{
			"app.html": {Data: []byte(`<!doctype html><html><head>{{.Head}}</head><body>{{.Body}}</body></html>`)},
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	}, opts...)
}

type upstreamStub struct {
	mu       sync.RWMutex
	handlers map[string]stubResponse
}

type stubResponse struct {
	status int
	body   string
}

func newUpstreamStub(initial map[string]stubResponse) *upstreamStub {
	copied := make(map[string]stubResponse, len(initial))
	for k, v := range initial {
		copied[k] = v
	}
	return &upstreamStub{handlers: copied}
}

func (s *upstreamStub) setHandlers(next map[string]stubResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()

	copied := make(map[string]stubResponse, len(next))
	for k, v := range next {
		copied[k] = v
	}
	s.handlers = copied
}

func (s *upstreamStub) answer() httpclienttest.Answer {
	return httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		s.mu.RLock()
		spec, ok := s.handlers[req.URL]
		s.mu.RUnlock()
		if !ok {
			return httpclienttest.Text("not found").WithStatus(http.StatusNotFound)
		}
		return httpclienttest.Text(spec.body).WithStatus(spec.status)
	})
}

func fixtureV1() map[string]stubResponse {
	apiBody := `{
		"object": "list",
		"data": [
			{
				"id": "glm-5",
				"type": "chat",
				"name": "GLM-5",
				"canonical_id": "zhipuai/glm-5",
				"cost": {"text": {"input": {"price": 1.0, "cache": {"read": 0.2}}, "output": {"price": 3.2}}},
				"limit": {"context": 204800, "output": 131072},
				"modalities": {"input": ["text"], "output": ["text"]},
				"capabilities": {"reasoning": {"supported": true}},
				"go": {"monthly_usage": {"go": 60, "go-plus": 240}}
			}
		]
	}`
	consoleHTML := `<table>
		<thead><tr><th>Model</th><th>Est. requests / 5 hr</th></tr></thead>
		<tbody>
			<tr>
				<th scope="row"><span>GLM-5</span></th>
				<td data-allowance-type="requests">
					<span data-plan="go"><span data-layer="current-value">1,800</span></span>
					<span data-plan="go-plus"><span data-layer="current-value">7,200</span></span>
				</td>
			</tr>
		</tbody>
	</table>`
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusOK, body: apiBody},
		crawl.OpenCodeConsoleURL:    {status: http.StatusOK, body: consoleHTML},
		crawl.CommandCodeGoURL:      {status: http.StatusOK, body: stubCommandCodeHTML(false)},
		crawl.OpenKodoModelsURL:     {status: http.StatusOK, body: stubOpenKodoModelsBody()},
		crawl.OpenKodoPlansURL:      {status: http.StatusOK, body: stubOpenKodoPlansBody()},
		crawl.TokenHarborPricingURL: {status: http.StatusOK, body: stubTokenHarborPricingBody()},
		crawl.TokenHarborModelsURL:  {status: http.StatusOK, body: stubTokenHarborModelsBody()},
		crawl.AALeaderboardURL:      {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:          {status: http.StatusOK, body: `{}`},
	}
}

func stubCommandCodeHTML(includeDeepSeek bool) string {
	modelsJSON := `{"id":"zhipuai/glm-5","slug":"glm-5","name":"GLM-5","vendor":"Z.AI","minPlanName":"Go","contextWindow":204800,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":38.0,"deal":"$undefined","tiers":[{"rates":{"input":1.0,"output":3.2,"cacheRead":0.2}}],"timeOfDay":"$undefined"}`
	rowsJSON := `{"name":"GLM-5","budgetUsd":10,"rates":{"inputCost":1.0,"outputCost":3.2,"cacheReadCost":0.2},"shape":{"inputTokens":800,"outputTokens":150,"cacheReadTokens":50000},"timeOfDay":"$undefined"}`
	if includeDeepSeek {
		modelsJSON += `,{"id":"deepseek/deepseek-v4.1-flash","slug":"deepseek-v4.1-flash","name":"DeepSeek V4.1 Flash","vendor":"DeepSeek","minPlanName":"Go","contextWindow":128000,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":32.4,"deal":"$undefined","tiers":[{"rates":{"input":0.15,"output":0.6,"cacheRead":0.003}}],"timeOfDay":"$undefined"}`
		rowsJSON += `,{"name":"DeepSeek V4.1 Flash","budgetUsd":10,"rates":{"inputCost":0.15,"outputCost":0.6,"cacheReadCost":0.003},"shape":{"inputTokens":800,"outputTokens":200,"cacheReadTokens":50000},"timeOfDay":"$undefined"}`
	}
	flight := `5:["$","$L10",null,{"models":[` + modelsJSON + `]}]
6:["$","$L11",null,{"rows":[` + rowsJSON + `],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
	escaped := strings.ReplaceAll(strings.ReplaceAll(flight, `"`, `\"`), "\n", `\n`)
	return `<html><script>self.__next_f.push([1,"` + escaped + `"])</script></html>`
}

func fixtureV2() map[string]stubResponse {
	apiBody := `{
		"object": "list",
		"data": [
			{
				"id": "glm-5",
				"type": "chat",
				"name": "GLM-5",
				"canonical_id": "zhipuai/glm-5",
				"cost": {"text": {"input": {"price": 1.0, "cache": {"read": 0.2}}, "output": {"price": 3.2}}},
				"limit": {"context": 204800, "output": 131072},
				"modalities": {"input": ["text"], "output": ["text"]},
				"capabilities": {"reasoning": {"supported": true}},
				"go": {"monthly_usage": {"go": 60, "go-plus": 240}}
			},
			{
				"id": "deepseek-v4.1-flash",
				"type": "chat",
				"name": "DeepSeek V4.1 Flash",
				"canonical_id": "deepseek/deepseek-v4.1-flash",
				"cost": {"text": {"input": {"price": 0.15, "cache": {"read": 0.003}}, "output": {"price": 0.6}}},
				"limit": {"context": 128000, "output": 16384},
				"modalities": {"input": ["text"], "output": ["text"]},
				"capabilities": {"reasoning": {"supported": true}},
				"go": {"monthly_usage": {"go": 100, "go-plus": 200}}
			}
		]
	}`
	consoleHTML := `<table>
		<thead><tr><th>Model</th><th>Est. requests / 5 hr</th></tr></thead>
		<tbody>
			<tr>
				<th scope="row"><span>GLM-5</span></th>
				<td data-allowance-type="requests">
					<span data-plan="go"><span data-layer="current-value">1,800</span></span>
					<span data-plan="go-plus"><span data-layer="current-value">7,200</span></span>
				</td>
			</tr>
			<tr>
				<th scope="row"><span>DeepSeek V4.1 Flash</span></th>
				<td data-allowance-type="requests">
					<span data-plan="go"><span data-layer="current-value">5,000</span></span>
					<span data-plan="go-plus"><span data-layer="current-value">10,000</span></span>
				</td>
			</tr>
		</tbody>
	</table>`
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusOK, body: apiBody},
		crawl.OpenCodeConsoleURL:    {status: http.StatusOK, body: consoleHTML},
		crawl.CommandCodeGoURL:      {status: http.StatusOK, body: stubCommandCodeHTML(true)},
		crawl.OpenKodoModelsURL:     {status: http.StatusOK, body: stubOpenKodoModelsBody()},
		crawl.OpenKodoPlansURL:      {status: http.StatusOK, body: stubOpenKodoPlansBody()},
		crawl.TokenHarborPricingURL: {status: http.StatusOK, body: stubTokenHarborPricingBody()},
		crawl.TokenHarborModelsURL:  {status: http.StatusOK, body: stubTokenHarborModelsBody()},
		crawl.AALeaderboardURL:      {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:          {status: http.StatusOK, body: `{}`},
	}
}

func stubOpenKodoModelsBody() string {
	return `{"models":[{"code":"glm-5","name":"GLM-5","kind":"chat","is_active":true,"provider":"glm","context_window":204800,"max_output":131072,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":1000000,"output_price_micros_per_mtok":3200000,"cached_input_price_micros_per_mtok":200000}]}`
}

func stubOpenKodoPlansBody() string {
	return `{"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],"model_allowances":{"lite":{"glm-5":25000000}}}`
}

func stubTokenHarborPricingBody() string {
	flight := `44:["$","$L48",null,{"costs":{"glm-5":0.001},"models":{"glm-5":{"tier":"agent","label":"GLM-5"}},"promos":{}}]`
	escaped := strings.ReplaceAll(strings.ReplaceAll(flight, `"`, `\"`), "\n", `\n`)
	return `<html><script>self.__next_f.push([1,"` + escaped + `"])</script></html>`
}

func stubTokenHarborModelsBody() string {
	flight := `29:["$","div",null,{"rows":[{"surface":"glm-5","label":"GLM-5","family":"z-ai","priceIn":1.0,"priceOut":3.2,"listIn":null,"listOut":null,"isFree":false,"inputModalities":["text"],"outputModalities":["text"],"cache":{"read":0.2,"write":null},"contextWindow":204800,"maxOutput":131072}],"freeRows":[],"otherRows":[]}]`
	escaped := strings.ReplaceAll(strings.ReplaceAll(flight, `"`, `\"`), "\n", `\n`)
	return `<html><script>self.__next_f.push([1,"` + escaped + `"])</script></html>`
}

func failingFixture() map[string]stubResponse {
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenCodeConsoleURL:    {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.CommandCodeGoURL:      {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoModelsURL:     {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoPlansURL:      {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.TokenHarborPricingURL: {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.TokenHarborModelsURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.AALeaderboardURL:      {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.ModelsDevURL:          {status: http.StatusBadGateway, body: "bad gateway"},
	}
}

var inertiaPageScriptRe = regexp.MustCompile(`(?is)<script\s(?:[^>]*\s)?data-page(?:[\s=][^>]*)?>(.*?)</script>`)

func extractPageProps(t *testing.T, res *webtest.Response) plancomparison.PageProps {
	t.Helper()

	res.AssertInertia("PlanComparison/Index")

	match := inertiaPageScriptRe.FindStringSubmatch(res.Body)
	if len(match) != 2 {
		t.Fatalf("missing data-page script tag in Inertia HTML:\n%s", res.Body)
	}

	var envelope struct {
		Props plancomparison.PageProps `json:"props"`
	}
	if err := json.Unmarshal([]byte(match[1]), &envelope); err != nil {
		t.Fatalf("unmarshal Inertia PageProps JSON %q: %v", match[1], err)
	}
	return envelope.Props
}

func TestPagePropsJSONOmitsNilPointersCleanly(t *testing.T) {
	props := plancomparison.PageProps{
		Database: models.DatabasePayload{
			Providers:  []models.Provider{{ID: "opencode", Name: "OpenCode Go"}},
			Plans:      []models.Plan{{ID: "oc-go", ProviderID: "opencode", Name: "OpenCode Go", MonthlyPriceUSD: 10, MonthlyCreditUSD: 60, HasAPIAccess: true, LimitMonthlyUSD: 60}},
			Models:     []models.AIModel{},
			Pricing:    []models.ModelPricing{},
			PlanModels: []models.PlanModelEstimate{},
		},
		FetchedAt:  "2026-12-04T10:00:00Z",
		RolledBack: false,
		RefreshURL: "/plan-comparison/refresh",
	}
	raw, err := json.Marshal(props)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decodedMap map[string]any
	if err := json.Unmarshal(raw, &decodedMap); err != nil {
		t.Fatalf("unmarshal to map failed: %v", err)
	}
	if _, exists := decodedMap["syncError"]; exists {
		t.Fatalf("expected nil syncError to be omitted, got JSON: %s", raw)
	}

	var decoded plancomparison.PageProps
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if decoded.RefreshURL != "/plan-comparison/refresh" || decoded.Database.Plans[0].ID != "oc-go" {
		t.Fatalf("unexpected decoded props: %+v", decoded)
	}
}

func TestPackageGetRendersInertiaPage(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(fixtureV1())
	httpclienttest.New(client).Respond("*", stub.answer())

	res := client.Get("/plan-comparison").
		AssertOK().
		AssertInertia("PlanComparison/Index").
		AssertProp("refreshUrl", "/plan-comparison/refresh")

	props := extractPageProps(t, res)
	if props.RefreshURL != "/plan-comparison/refresh" {
		t.Fatalf("RefreshURL = %q, want %q", props.RefreshURL, "/plan-comparison/refresh")
	}
	if props.SyncError != nil {
		t.Fatalf("unexpected SyncError: %q", *props.SyncError)
	}
	if len(props.Database.Models) != 1 || props.Database.Models[0].ID != "glm-5" {
		t.Fatalf("unexpected models in props: %+v", props.Database.Models)
	}
	if len(props.Database.Pricing) != 4 {
		t.Fatalf("unexpected pricing in props: %+v", props.Database.Pricing)
	}
	if len(props.Database.PlanModels) != 5 || props.Database.PlanModels[0].ModelID != "glm-5" {
		t.Fatalf("unexpected plan_models in props: %+v", props.Database.PlanModels)
	}
	cmdPM := props.Database.PlanModels[0]
	if cmdPM.PlanID != "cmd-go" || cmdPM.EstPerMonth == nil || *cmdPM.EstPerMonth != 887 {
		t.Fatalf("unexpected cmd-go estimate: %+v", cmdPM)
	}
	pm := props.Database.PlanModels[1]
	if pm.PlanID != "oc-go" || pm.EstPer5h == nil || *pm.EstPer5h != 1800 ||
		pm.EstPerWeek == nil || *pm.EstPerWeek != 4500 ||
		pm.EstPerMonth == nil || *pm.EstPerMonth != 9000 {
		t.Fatalf("expected oc-go console-derived estimates (1800, 4500, 9000), got %+v", pm)
	}
	plusPM := props.Database.PlanModels[2]
	if plusPM.PlanID != "oc-go-plus" || plusPM.EstPer5h == nil || *plusPM.EstPer5h != 7200 ||
		plusPM.EstPerWeek == nil || *plusPM.EstPerWeek != 18000 ||
		plusPM.EstPerMonth == nil || *plusPM.EstPerMonth != 36000 {
		t.Fatalf("expected oc-go-plus console-derived estimates (7200, 18000, 36000), got %+v", plusPM)
	}
}

func TestPackageServiceAccessorsViaFrom(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(fixtureV1())
	httpclienttest.New(client).Respond("*", stub.answer())

	ctx := client.Context()
	res, err := plancomparison.From(ctx).Sync(ctx)
	if err != nil {
		t.Fatalf("Package.Sync via From: %v", err)
	}
	if res.SyncError != nil {
		t.Fatalf("unexpected SyncError: %q", *res.SyncError)
	}
	if len(res.Database.Models) != 1 || len(res.Database.PlanModels) != 5 {
		t.Fatalf("unexpected sync result: models=%d planModels=%d", len(res.Database.Models), len(res.Database.PlanModels))
	}

	loaded, err := plancomparison.From(ctx).LoadPageData(ctx, false)
	if err != nil {
		t.Fatalf("Package.LoadPageData via From: %v", err)
	}
	if len(loaded.Database.Models) != 1 || len(loaded.Database.PlanModels) != 5 {
		t.Fatalf("unexpected loaded result: models=%d planModels=%d", len(loaded.Database.Models), len(loaded.Database.PlanModels))
	}
}

func TestPackageGetRendersGracefullyWhenInitialCrawlFails(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(failingFixture())
	httpclienttest.New(client).Respond("*", stub.answer())

	res := client.Get("/plan-comparison").
		AssertOK().
		AssertInertia("PlanComparison/Index")

	props := extractPageProps(t, res)
	if props.SyncError == nil || !strings.Contains(*props.SyncError, "502") {
		t.Fatalf("expected SyncError containing 502, got %v", props.SyncError)
	}
	if len(props.Database.Models) != 0 {
		t.Fatalf("expected empty models on failed initial crawl, got %+v", props.Database.Models)
	}
	if props.RefreshURL != "/plan-comparison/refresh" {
		t.Fatalf("RefreshURL = %q, want %q", props.RefreshURL, "/plan-comparison/refresh")
	}
}

func TestPackageRefreshUpdatesDBEnforcesThrottleAndRollsBack(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(fixtureV1())
	httpclienttest.New(client).Respond("*", stub.answer())

	// Initial GET auto-syncs v1 and creates snapshot version 1.
	client.Get("/plan-comparison").AssertOK()

	// Update upstream fixture to v2 and POST refresh -> 200, updated DB, snapshot version 2.
	stub.setHandlers(fixtureV2())
	refreshed := client.PostJSON("/plan-comparison/refresh", nil).
		AssertOK().
		JSON[models.SyncResult]()

	if refreshed.SyncError != nil {
		t.Fatalf("unexpected SyncError on refresh: %q", *refreshed.SyncError)
	}
	if len(refreshed.Database.Models) != 2 {
		t.Fatalf("len(Database.Models) = %d, want 2", len(refreshed.Database.Models))
	}
	pricingByKey := make(map[string]models.ModelPricing, len(refreshed.Database.Pricing))
	for _, p := range refreshed.Database.Pricing {
		pricingByKey[p.ProviderID+":"+p.ModelID] = p
	}
	if dsPricing, ok := pricingByKey["opencode:deepseek-v4.1-flash"]; !ok ||
		dsPricing.Input != 0.15 || dsPricing.Output != 0.6 || dsPricing.CacheRead != 0.003 {
		t.Fatalf("unexpected opencode deepseek-v4.1-flash pricing: %+v", dsPricing)
	}
	if ccDSPricing, ok := pricingByKey["command-code:deepseek-v4.1-flash"]; !ok || ccDSPricing.Input != 0.15 {
		t.Fatalf("unexpected command-code deepseek-v4.1-flash pricing: %+v", ccDSPricing)
	}
	estByKey := make(map[string]models.PlanModelEstimate, len(refreshed.Database.PlanModels))
	for _, e := range refreshed.Database.PlanModels {
		estByKey[e.PlanID+":"+e.ModelID] = e
	}
	if dsEst, ok := estByKey["oc-go:deepseek-v4.1-flash"]; !ok ||
		dsEst.EstPer5h == nil || *dsEst.EstPer5h != 5000 ||
		dsEst.EstPerWeek == nil || *dsEst.EstPerWeek != 12500 ||
		dsEst.EstPerMonth == nil || *dsEst.EstPerMonth != 25000 {
		t.Fatalf("expected deepseek oc-go console-derived estimates (5000, 12500, 25000), got %+v", dsEst)
	}
	if dsPlusEst, ok := estByKey["oc-go-plus:deepseek-v4.1-flash"]; !ok ||
		dsPlusEst.MonthlyCreditsUSD != 200 ||
		dsPlusEst.EstPer5h == nil || *dsPlusEst.EstPer5h != 10000 ||
		dsPlusEst.EstPerWeek == nil || *dsPlusEst.EstPerWeek != 25000 ||
		dsPlusEst.EstPerMonth == nil || *dsPlusEst.EstPerMonth != 50000 {
		t.Fatalf("expected deepseek oc-go-plus console-derived estimates (10000, 25000, 50000), got %+v", dsPlusEst)
	}
	if cmdDSEst, ok := estByKey["cmd-go:deepseek-v4.1-flash"]; !ok || cmdDSEst.EstPerMonth == nil || *cmdDSEst.EstPerMonth != 25600 {
		t.Fatalf("expected deepseek cmd-go estimates, got %+v", cmdDSEst)
	}

	version, err := db.SelectOne[uint64](client.Context(), "SELECT MAX(version) FROM plan_comparison_plan_snapshots")
	if err != nil {
		t.Fatalf("query max snapshot version: %v", err)
	}
	if version != 2 {
		t.Fatalf("snapshot version = %d, want 2", version)
	}

	// Immediate second POST refresh is throttled -> 429.
	client.PostJSON("/plan-comparison/refresh", nil).AssertStatus(http.StatusTooManyRequests)

	// Advance past throttle window with failing API while DB rows exist -> 200 with syncError and existing models preserved.
	client.Travel(61 * time.Second)
	stub.setHandlers(failingFixture())
	preserved := client.PostJSON("/plan-comparison/refresh", nil).
		AssertOK().
		JSON[models.SyncResult]()

	if preserved.SyncError == nil || !strings.Contains(*preserved.SyncError, "502") {
		t.Fatalf("expected SyncError containing 502, got %v", preserved.SyncError)
	}
	if len(preserved.Database.Models) != 2 {
		t.Fatalf("expected 2 preserved models, got %d", len(preserved.Database.Models))
	}

	// Clear model/estimate tables while snapshot remains, advance 61s, failing API -> rolls back snapshot and returns rolledBack: true.
	for _, stmt := range []string{
		"DELETE FROM plan_comparison_plan_model_estimates",
		"DELETE FROM plan_comparison_model_pricing",
		"DELETE FROM plan_comparison_models",
	} {
		if _, err := db.Exec(client.Context(), stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	client.Travel(61 * time.Second)
	rolledBack := client.PostJSON("/plan-comparison/refresh", nil).
		AssertOK().
		JSON[models.SyncResult]()

	if !rolledBack.RolledBack {
		t.Fatalf("expected RolledBack = true")
	}
	if rolledBack.SyncError != nil {
		t.Fatalf("expected SyncError = nil after rollback, got %q", *rolledBack.SyncError)
	}
	if len(rolledBack.Database.Models) != 2 {
		t.Fatalf("expected 2 restored models, got %d", len(rolledBack.Database.Models))
	}

	// Verify 3-snapshot retention after 2 more successful syncs (total 4 syncs -> max 3 rows).
	stub.setHandlers(fixtureV2())
	for range 2 {
		client.Travel(61 * time.Second)
		client.PostJSON("/plan-comparison/refresh", nil).AssertOK()
	}
	snapCount, err := db.SelectOne[int](client.Context(), "SELECT COUNT(*) FROM plan_comparison_plan_snapshots")
	if err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 3 {
		t.Fatalf("plan_comparison_plan_snapshots count = %d, want 3", snapCount)
	}

	// Empty DB + no snapshots + failing API -> 502 JSON with syncError.
	emptyClient := newApp(t)
	httpclienttest.New(emptyClient).Respond("*", newUpstreamStub(failingFixture()).answer())
	emptyErr := emptyClient.PostJSON("/plan-comparison/refresh", nil).
		AssertStatus(http.StatusBadGateway).
		JSON[models.SyncResult]()
	if emptyErr.SyncError == nil || !strings.Contains(*emptyErr.SyncError, "502") {
		t.Fatalf("expected SyncError on empty 502 refresh, got %v", emptyErr.SyncError)
	}
}

func TestPackageRegisterIsIdempotentAndRunsSyncCommand(t *testing.T) {
	sharedPkg := plancomparison.New()

	// Collect migrations before building apps (simulating RefreshDatabase / CLI tooling),
	// then register the exact same *Package value on two apps with distinct env configs.
	migs, err := laravel.Migrations(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{sharedPkg},
	})
	if err != nil {
		t.Fatalf("laravel.Migrations: %v", err)
	}
	if len(migs) != 7 {
		t.Fatalf("len(Migrations) = %d, want 7", len(migs))
	}

	t.Run("isolated config across shared package registrations", func(t *testing.T) {
		client1 := newAppWithPackage(t, sharedPkg, laraveltest.Env(map[string]string{
			"PLAN_COMPARISON_PATH":      "/p1",
			"PLAN_COMPARISON_AUTO_SYNC": "false",
		}))
		client2 := newAppWithPackage(t, sharedPkg, laraveltest.Env(map[string]string{
			"PLAN_COMPARISON_PATH":      "/p2",
			"PLAN_COMPARISON_AUTO_SYNC": "true",
		}))
		httpclienttest.New(client1).Respond("*", newUpstreamStub(fixtureV1()).answer())
		httpclienttest.New(client2).Respond("*", newUpstreamStub(fixtureV1()).answer())

		// App 1 must retain /p1 + AutoSyncOnEmpty=false even after client2 registered sharedPkg.
		if got := plancomparison.From(client1.Context()).Config(); got.BasePath != "/p1" || got.AutoSyncOnEmpty {
			t.Fatalf("client1 Config = %+v, want BasePath=/p1 AutoSyncOnEmpty=false", got)
		}
		if got := plancomparison.From(client2.Context()).Config(); got.BasePath != "/p2" || !got.AutoSyncOnEmpty {
			t.Fatalf("client2 Config = %+v, want BasePath=/p2 AutoSyncOnEmpty=true", got)
		}

		res1 := client1.Get("/p1").AssertOK().AssertInertia("PlanComparison/Index")
		props1 := extractPageProps(t, res1)
		if props1.RefreshURL != "/p1/refresh" || len(props1.Database.Models) != 0 {
			t.Fatalf("client1 props = %+v, want RefreshURL=/p1/refresh and 0 models", props1)
		}
		client1.Get("/p2").AssertNotFound()

		res2 := client2.Get("/p2").AssertOK().AssertInertia("PlanComparison/Index")
		props2 := extractPageProps(t, res2)
		if props2.RefreshURL != "/p2/refresh" || len(props2.Database.Models) != 1 {
			t.Fatalf("client2 props = %+v, want RefreshURL=/p2/refresh and 1 model", props2)
		}
		client2.Get("/p1").AssertNotFound()
	})

	t.Run("sync command populates database", func(t *testing.T) {
		client := newAppWithPackage(t, sharedPkg, laraveltest.Env(map[string]string{
			"PLAN_COMPARISON_AUTO_SYNC": "false",
		}))
		httpclienttest.New(client).Respond("*", newUpstreamStub(fixtureV1()).answer())

		client.Command("plancomparison:sync").
			AssertSuccessful().
			AssertErrorOutputContains("Synced 1 models")
		client.AssertDatabaseHas("plan_comparison_models", db.Values{"id": "glm-5"})
	})

	t.Run("sync command warns and exits 0 on partial provider failure", func(t *testing.T) {
		partial := fixtureV1()
		partial[crawl.CommandCodeGoURL] = stubResponse{status: http.StatusInternalServerError, body: "down"}
		client := newAppWithPackage(t, sharedPkg, laraveltest.Env(map[string]string{
			"PLAN_COMPARISON_AUTO_SYNC": "false",
		}))
		httpclienttest.New(client).Respond("*", newUpstreamStub(partial).answer())

		client.Command("plancomparison:sync").
			AssertSuccessful().
			AssertErrorOutputContains("Sync warning:")
		client.AssertDatabaseHas("plan_comparison_models", db.Values{"id": "glm-5"})
	})

	t.Run("root path normalization", func(t *testing.T) {
		rootClient := newAppWithPackage(t, plancomparison.New(func(cfg *plancomparison.Config) {
			cfg.BasePath = "///"
			cfg.AutoSyncOnEmpty = false
		}))
		rootRes := rootClient.Get("/").AssertOK().AssertInertia("PlanComparison/Index")
		rootProps := extractPageProps(t, rootRes)
		if rootProps.RefreshURL != "/refresh" {
			t.Fatalf("root RefreshURL = %q, want /refresh", rootProps.RefreshURL)
		}
	})
}

func TestPackageSharedInstanceIsSafeInParallel(t *testing.T) {
	sharedPkg := plancomparison.New()

	cases := []struct {
		name     string
		path     string
		autoSync string
		wantLen  int
	}{
		{name: "alpha", path: "/alpha", autoSync: "false", wantLen: 0},
		{name: "beta", path: "/beta", autoSync: "true", wantLen: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newAppWithPackage(t, sharedPkg, laraveltest.Env(map[string]string{
				"PLAN_COMPARISON_PATH":      tc.path,
				"PLAN_COMPARISON_AUTO_SYNC": tc.autoSync,
			}))
			httpclienttest.New(client).Respond("*", newUpstreamStub(fixtureV1()).answer())

			res := client.Get(tc.path).AssertOK().AssertInertia("PlanComparison/Index")
			props := extractPageProps(t, res)
			if props.RefreshURL != tc.path+"/refresh" {
				t.Fatalf("RefreshURL = %q, want %q", props.RefreshURL, tc.path+"/refresh")
			}
			if len(props.Database.Models) != tc.wantLen {
				t.Fatalf("len(Models) = %d, want %d", len(props.Database.Models), tc.wantLen)
			}
		})
	}
}

func TestPackageSeederScheduleAndStartupValidation(t *testing.T) {
	client := newApp(t)
	client.Seed("plancomparison:plans")
	client.AssertDatabaseHas("plan_comparison_providers", db.Values{"id": "opencode"})
	client.AssertDatabaseHas("plan_comparison_providers", db.Values{"id": "command-code"})
	client.AssertDatabaseHas("plan_comparison_plans", db.Values{"id": "oc-go"})
	client.AssertDatabaseHas("plan_comparison_plans", db.Values{"id": "oc-go-plus"})
	client.AssertDatabaseHas("plan_comparison_plans", db.Values{"id": "cmd-go"})

	client.Command("schedule:list").
		AssertSuccessful().
		AssertOutputContains("plancomparison:sync")

	noScheduleClient := newApp(t, laraveltest.Env(map[string]string{
		"PLAN_COMPARISON_SCHEDULE": "false",
	}))
	noScheduleClient.Command("schedule:list").
		AssertSuccessful().
		AssertOutputMissing("plancomparison:sync")

	_, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Env:    config.NewEnv(nil),
		Packages: []laravel.Package{
			plancomparison.New(func(cfg *plancomparison.Config) {
				cfg.RefreshThrottle = 0
			}),
		},
	})
	if err == nil || !strings.Contains(err.Error(), "RefreshThrottle") {
		t.Fatalf("expected RefreshThrottle startup error, got %v", err)
	}
}

func TestRefreshWithPartialFailureReturns200WithSyncError(t *testing.T) {
	client := newApp(t)
	partial := fixtureV1()
	partial[crawl.CommandCodeGoURL] = stubResponse{status: http.StatusBadGateway, body: "cmd-go down"}
	httpclienttest.New(client).Respond("*", newUpstreamStub(partial).answer())

	refreshed := client.PostJSON("/plan-comparison/refresh", nil).
		AssertOK().
		JSON[models.SyncResult]()

	if refreshed.SyncError == nil || !strings.Contains(*refreshed.SyncError, "502") {
		t.Fatalf("expected SyncError containing 502 on partial failure, got %v", refreshed.SyncError)
	}
	if len(refreshed.Database.Models) != 1 || refreshed.Database.Models[0].ID != "glm-5" {
		t.Fatalf("expected opencode model glm-5 persisted despite command-code failure, got %+v", refreshed.Database.Models)
	}
}

func TestRefreshThrottleIsGlobalAcrossIPs(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).Respond("*", newUpstreamStub(fixtureV1()).answer())

	client.WithIP("203.0.113.1").
		PostJSON("/plan-comparison/refresh", nil).
		AssertOK()
	// A different client IP must not mint a fresh throttle bucket.
	client.WithIP("198.51.100.9").
		PostJSON("/plan-comparison/refresh", nil).
		AssertStatus(http.StatusTooManyRequests)
}
