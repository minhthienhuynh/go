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
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusOK, body: apiBody},
		crawl.CommandCodeGoURL:      {status: http.StatusOK, body: stubCommandCodeHTML(false)},
		crawl.OpenKodoModelsURL:     {status: http.StatusOK, body: stubOpenKodoModelsBody()},
		crawl.OpenKodoPlansURL:      {status: http.StatusOK, body: stubOpenKodoPlansBody()},
		crawl.TokenHarborPricingURL: {status: http.StatusOK, body: stubTokenHarborPricingBody()},
		crawl.TokenHarborModelsURL:  {status: http.StatusOK, body: stubTokenHarborModelsBody()},
		crawl.VercelTokenPassURL:    {status: http.StatusOK, body: stubVercelTokenPassBody()},
		crawl.OpenDesignPricingURL:  {status: http.StatusOK, body: stubOpenDesignUsageBody()},
		crawl.OpenDesignModelsURL:   {status: http.StatusOK, body: stubOpenDesignModelsBody()},
		crawl.RouterPlusPricingURL:  {status: http.StatusOK, body: stubRouterPlusPricingBody()},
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
				"name": "DeepSeek V4.1 Flash 1214",
				"canonical_id": "deepseek/deepseek-v4.1-flash-1214",
				"cost": {"text": {"input": {"price": 0.15, "cache": {"read": 0.003}}, "output": {"price": 0.6}}},
				"limit": {"context": 128000, "output": 16384},
				"modalities": {"input": ["text"], "output": ["text"]},
				"capabilities": {"reasoning": {"supported": true}},
				"go": {"monthly_usage": {"go": 100, "go-plus": 200}}
			}
		]
	}`
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusOK, body: apiBody},
		crawl.CommandCodeGoURL:      {status: http.StatusOK, body: stubCommandCodeHTML(true)},
		crawl.OpenKodoModelsURL:     {status: http.StatusOK, body: stubOpenKodoModelsBody()},
		crawl.OpenKodoPlansURL:      {status: http.StatusOK, body: stubOpenKodoPlansBody()},
		crawl.TokenHarborPricingURL: {status: http.StatusOK, body: stubTokenHarborPricingBody()},
		crawl.TokenHarborModelsURL:  {status: http.StatusOK, body: stubTokenHarborModelsBody()},
		crawl.VercelTokenPassURL:    {status: http.StatusOK, body: stubVercelTokenPassBody()},
		crawl.OpenDesignPricingURL:  {status: http.StatusOK, body: strings.Replace(stubOpenDesignUsageBody(), `$220</span>`, `$225</span>`, 1)},
		crawl.OpenDesignModelsURL:   {status: http.StatusOK, body: strings.Replace(stubOpenDesignModelsBody(), `<s class="price-orig">$0.3</s><span class="price-eff">$0.105/M</span> in`, `<s class="price-orig">$0.31</s><span class="price-eff">$0.105/M</span> in`, 1)},
		crawl.RouterPlusPricingURL:  {status: http.StatusOK, body: stubRouterPlusPricingBody()},
		crawl.AALeaderboardURL:      {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:          {status: http.StatusOK, body: `{}`},
	}
}

type openDesignFixtureRow struct {
	usageKey   string
	name       string
	routerID   string
	credits    string
	estPerWeek string
	input      string
	output     string
	cache      string
	listInput  string
	listOutput string
	listCache  string
	context    string
	reasoning  string
	inputMods  string
	discount   bool
}

func (r openDesignFixtureRow) listPrices() (string, string, string) {
	if r.listInput == "" && r.listOutput == "" && r.listCache == "" {
		return r.input, r.output, r.cache
	}
	return r.listInput, r.listOutput, r.listCache
}

var openDesignFixtureRows = []openDesignFixtureRow{
	{"deepseek-v4-pro", "DeepSeek V4 Pro", "deepseek-v4-pro", "60", "3,120", "0.264", "0.792", "0.0088", "1.32", "3.96", "0.044", "1048000", "1", "text", true},
	{"kimi-k2-7-code", "Kimi K2.7 Code", "kimi-k2.7-code", "60", "3,750", "0.9025", "3.8", "0.1805", "0.95", "4", "0.19", "262000", "1", "text,image", true},
	{"hy4-flash", "Hunyuan Hy4 Flash", "hy4-flash", "60", "48,500", "0.0665", "0.26695", "0.00285", "0.07", "0.281", "0.003", "1048576", "1", "text,image", true},
	{"hy4-preview", "Hunyuan Hy4 Preview", "hy4-preview", "60", "3,920", "0.7923", "2.37595", "0.0399", "0.834", "2.501", "0.042", "1048576", "1", "text", true},
	{"claude-haiku-5-5", "Claude Haiku 5.5", "claude-haiku-5.5", "15", "5,400", "0.095", "0.475", "0.0095", "0.1", "0.5", "0.01", "1000000", "1", "text,image,file", true},
	{"mimo-v2-6-pro", "MiMo V2.6 Pro", "mimo-v2.6-pro", "15", "6,650", "0.435", "0.87", "0.0036", "", "", "", "1048576", "1", "text,image,audio,video", false},
	{"gpt-6-luna", "GPT-6 Luna", "gpt-6-luna", "15", "12,100", "0.095", "0.475", "0.0095", "0.1", "0.5", "0.01", "1050000", "1", "text,image,file", true},
	{"minimax-m4", "MiniMax M4", "minimax-m4", "60", "15,000", "0.8", "3.1", "0.05", "", "", "", "1000000", "0", "text", false},
	{"minimax-m3-1-flash", "MiniMax M3.1 Flash", "minimax-m3.1-flash", "60", "16,300", "0.1425", "0.57", "0.01425", "0.15", "0.6", "0.015", "1000000", "1", "text,image,video", true},
	{"glm-5-3-flash", "GLM-5.3 Flash", "glm-5.3-flash", "60", "18,000", "0.075", "0.25", "0.015", "", "", "", "1048000", "1", "text,image,video", false},
	{"hy4-1-flash", "Hunyuan Hy4.1 Flash", "hy4.1-flash", "60", "97,000", "0.035", "0.1405", "0.0015", "", "", "", "1048576", "0", "text,image", false},
	{"deepseek-v4-flash-vision-exp", "DeepSeek V4 Flash Vision Exp", "deepseek-v4-flash-vision-exp", "60", "19,000", "0.176", "0.528", "0.0056", "0.44", "1.32", "0.014", "1048576", "1", "text,image", true},
	{"mimo-v2-6-flash", "MiMo V2.6 Flash", "mimo-v2.6-flash", "15", "20,675", "0.14", "0.28", "0.0028", "", "", "", "1048576", "1", "text,image,audio,video", false},
	{"deepseek-v4-flash", "DeepSeek V4 Flash", "deepseek-v4-flash", "60", "36,700", "0.176", "0.528", "0.0056", "0.44", "1.32", "0.014", "1048576", "1", "text", true},
	{"kimi-k3-2-flash", "Kimi K3.2 Flash", "kimi-k3.2-flash", "100", "121,333", "0.3", "1.2", "0.006", "", "", "", "1048000", "1", "text", false},
	{"kimi-k3-2-flash-eco", "Kimi K3.2 Flash Eco", "", "140", "173,333", "", "", "", "", "", "", "", "", "", false},
	{"deepseek-v4-1-flash", "DeepSeek V4.1 Flash 1214", "deepseek-v4.1-flash-1214", "140", "173,333", "0.06", "0.24", "0.0012", "0.3", "1.2", "0.006", "1048576", "1", "text,image", true},
	{"deepseek-v4-1-flash-eco", "DeepSeek V4.1 Flash Eco", "deepseek-v4.1-flash-eco", "220", "266,933", "0.105", "0.42", "0.0021", "0.3", "1.2", "0.006", "1048576", "1", "text,image", true},
}

func stubOpenDesignUsageBody() string {
	var b strings.Builder
	b.WriteString(`<html><body><section class="design-plan-usage" data-design-plan-usage data-tier="go" data-usage-axis="regular" data-eco-all-tiers>`)
	for _, r := range openDesignFixtureRows {
		b.WriteString(`<div class="dpu-row" role="row" data-usage-model="` + r.usageKey + `:regular"><span class="dpu-model"><strong>` + r.name + `</strong></span><span class="dpu-number"><span data-usage-value="go">` + r.estPerWeek + `</span></span><span class="dpu-number"><span data-usage-value="go">$` + r.credits + `</span></span></div>`)
	}
	b.WriteString(`<div class="dpu-row" role="row" data-usage-model="deepseek-v4-1-flash:valley" data-deepseek-valley-row hidden><span class="dpu-model"><strong>DeepSeek V4.1 Flash 1214</strong></span><span class="dpu-number"><span data-usage-value="go">346,666</span></span><span class="dpu-number"><span data-usage-value="go">$71.43 / week</span></span></div>`)
	b.WriteString(`<div class="dpu-row dpu-axis" aria-hidden="true"><span>100</span></div></section></body></html>`)
	return b.String()
}

func stubOpenDesignModelsBody() string {
	var b strings.Builder
	b.WriteString(`<html><body>`)
	for _, r := range openDesignFixtureRows {
		if r.routerID == "" {
			continue
		}
		b.WriteString(`<article class="model-row" data-model-row data-id="` + r.routerID + `" data-name="` + r.name + `" data-type="llm" data-input-mods="` + r.inputMods + `" data-input="` + r.input + `" data-cache-price="` + r.cache + `" data-context="` + r.context + `" data-reasoning="` + r.reasoning + `"><div class="model-row-meta">`)
		if r.discount {
			listInput, listOutput, listCache := r.listPrices()
			b.WriteString(`<span class="mono-val"><s class="price-orig">$` + listInput + `</s><span class="price-eff">$` + r.input + `/M</span> in</span>`)
			b.WriteString(`<span class="mono-val"><s class="price-orig">$` + listOutput + `</s><span class="price-eff">$` + r.output + `/M</span> out</span>`)
			b.WriteString(`<span class="mono-val"><s class="price-orig">$` + listCache + `</s><span class="price-eff">$` + r.cache + `/M</span> cache</span>`)
		} else {
			b.WriteString(`<span class="mono-val"><span class="price-plain">$` + r.input + `/M</span> in</span>`)
			b.WriteString(`<span class="mono-val"><span class="price-plain">$` + r.output + `/M</span> out</span>`)
			b.WriteString(`<span class="mono-val"><span class="price-plain">$` + r.cache + `/M</span> cache</span>`)
		}
		b.WriteString(`</div></article>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

func stubOpenKodoModelsBody() string {
	return `{"models":[{"code":"glm-5","name":"GLM-5","kind":"chat","is_active":true,"provider":"glm","context_window":204800,"max_output":131072,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":1000000,"output_price_micros_per_mtok":3200000,"cached_input_price_micros_per_mtok":200000}]}`
}

func stubOpenKodoPlansBody() string {
	return `{"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000},{"code":"go","price_cents":990,"included_credits_micros":120000000,"credits_per_5h_micros":18000000,"credits_per_week_micros":36000000}],"model_allowances":{"lite":{"glm-5":25000000},"go":{"glm-5":75000000}},"model_requests":{"lite":{"glm-5":{"five_hour":330,"monthly":840}}}}`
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

func stubVercelTokenPassBody() string {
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
| GLM 5.3 | ` + "`zai/glm-5.3`" + ` |
| GLM 5.4 | ` + "`zai/glm-5.4`" + ` |
| DeepSeek V4.1 Flash | ` + "`deepseek/deepseek-v4.1-flash`" + ` |
| DeepSeek V4.1 Flash 1017 | ` + "`deepseek/deepseek-v4.1-flash-1017`" + ` |
| DeepSeek V4.1 Flash 1214 | ` + "`deepseek/deepseek-v4.1-flash-1214`" + ` |
| Kimi K3 | ` + "`moonshotai/kimi-k3`" + ` |
| Kimi K3.1 Pro | ` + "`moonshotai/kimi-k3.1-pro`" + ` |
| GLM 5.3 Flash | ` + "`zai/glm-5.3-flash`" + ` |
| Amazon Ergo 1.0 | ` + "`amazon/ergo-1.0`" + ` |

### List price

| Model | Input | Cached input | Output |
| --- | --- | --- | --- |
| GLM 5.3 | $1.40 | $0.26 | $4.40 |
| GLM 5.4 | $1.20 | $0.22 | $4.00 |
| DeepSeek V4.1 Flash | $0.15 | $0.003 | $0.60 |
| DeepSeek V4.1 Flash 1017 | $0.15 | $0.003 | $0.60 |
| DeepSeek V4.1 Flash 1214 | $0.15 | $0.003 | $0.60 |
| Kimi K3 | $3.00 | $0.30 | $15.00 |
| Kimi K3.1 Pro | $2.00 | $0.20 | $10.00 |
| GLM 5.3 Flash | $0.15 | $0.03 | $0.50 |
| Amazon Ergo 1.0 | $1.00 | $0.03 | $3.00 |
`
}

func stubRouterPlusPricingBody() string {
	return `# Pricing

## RouterPlus Pass

A pass is a monthly allowance for DeepSeek V4.1 Flash 1214 (` + "`deepseek/deepseek-v4.1-flash-1214`" + `).

| | RouterPlus Pass | RouterPlus Pass Plus | RouterPlus Pass Max |
|---|---|---|---|
| Price a month | $5 | $10 | $50 |
| Usage a month | $125 | $260 | $1,500 |

- Each request takes its list price from the allowance: $0.30 input, $0.006 cached input and
  $1.20 output per 1M tokens, at every hour.
`
}

func failingFixture() map[string]stubResponse {
	return map[string]stubResponse{
		crawl.OpenCodeAPIURL:        {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.CommandCodeGoURL:      {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoModelsURL:     {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoPlansURL:      {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.TokenHarborPricingURL: {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.TokenHarborModelsURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.VercelTokenPassURL:    {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenDesignPricingURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenDesignModelsURL:   {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.RouterPlusPricingURL:  {status: http.StatusBadGateway, body: "bad gateway"},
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

func TestPackageGetExposesModelMap(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(fixtureV1())
	httpclienttest.New(client).Respond("*", stub.answer())

	res := client.Get("/plan-comparison").AssertOK().AssertInertia("PlanComparison/Index")
	props := extractPageProps(t, res)
	if len(props.ModelMap) == 0 {
		t.Fatal("expected non-empty ModelMap in page props")
	}
	found := false
	for _, entry := range props.ModelMap {
		if entry.CanonicalID == "deepseek-v4.1-flash-1214" {
			for _, raw := range entry.RawIDs {
				if raw.Provider == "opencode" && raw.RawID == "deepseek-v4.1-flash" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("ModelMap missing opencode deepseek-v4.1-flash -> deepseek-v4.1-flash-1214: %+v", props.ModelMap)
	}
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

func TestPackageGetExposesMappingGaps(t *testing.T) {
	client := newApp(t)
	stub := newUpstreamStub(fixtureV1())
	modelsBody := `{"models":[
		{"code":"glm-5","name":"GLM-5","kind":"chat","is_active":true,"provider":"glm","context_window":204800,"max_output":131072,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":1000000,"output_price_micros_per_mtok":3200000,"cached_input_price_micros_per_mtok":200000},
		{"code":"unmapped-kodo-2026","name":"Unmapped Kodo 2026","kind":"chat","is_active":true,"provider":"x","context_window":1000000,"max_output":65536,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":100000,"output_price_micros_per_mtok":500000,"cached_input_price_micros_per_mtok":10000}
	]}`
	plansBody := `{"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000}],"model_allowances":{"lite":{"glm-5":25000000,"unmapped-kodo-2026":10000000}},"model_requests":{"lite":{"glm-5":{"five_hour":330,"monthly":840},"unmapped-kodo-2026":{"five_hour":40,"monthly":400}}}}`
	handlers := fixtureV1()
	handlers[crawl.OpenKodoModelsURL] = stubResponse{status: http.StatusOK, body: modelsBody}
	handlers[crawl.OpenKodoPlansURL] = stubResponse{status: http.StatusOK, body: plansBody}
	stub.setHandlers(handlers)
	httpclienttest.New(client).Respond("*", stub.answer())

	res := client.Get("/plan-comparison").AssertOK().AssertInertia("PlanComparison/Index")
	props := extractPageProps(t, res)
	want := models.ModelMapGap{Provider: "openkodo", RawID: "unmapped-kodo-2026"}
	if len(props.MappingGaps) != 1 || props.MappingGaps[0] != want {
		t.Fatalf("MappingGaps = %+v, want %+v", props.MappingGaps, want)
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
	if len(props.Database.Models) != 24 {
		t.Fatalf("unexpected models in props: got %d", len(props.Database.Models))
	}
	foundGLM := false
	for _, m := range props.Database.Models {
		if m.ID == "glm-5" {
			foundGLM = true
		}
	}
	if !foundGLM {
		t.Fatalf("expected glm-5 in models: %+v", props.Database.Models)
	}
	if len(props.Database.Pricing) != 30 {
		t.Fatalf("unexpected pricing in props: got %d", len(props.Database.Pricing))
	}
	if len(props.Database.PlanModels) != 30 || props.Database.PlanModels[0].ModelID != "glm-5" {
		t.Fatalf("unexpected plan_models in props: got %d", len(props.Database.PlanModels))
	}
	cmdPM := props.Database.PlanModels[0]
	if cmdPM.PlanID != "cmd-go" || cmdPM.EstPerMonth == nil || *cmdPM.EstPerMonth != 887 {
		t.Fatalf("unexpected cmd-go estimate: %+v", cmdPM)
	}
	pm := props.Database.PlanModels[1]
	if pm.PlanID != "oc-go" || pm.EstPer5h == nil || *pm.EstPer5h != 822 ||
		pm.EstPerWeek == nil || *pm.EstPerWeek != 2060 ||
		pm.EstPerMonth == nil || *pm.EstPerMonth != 4110 {
		t.Fatalf("expected oc-go API-derived estimates (822, 2060, 4110), got %+v", pm)
	}
	var vcPM *models.PlanModelEstimate
	vcCount := 0
	for i := range props.Database.PlanModels {
		pm := props.Database.PlanModels[i]
		if pm.PlanID != "vc-pass" {
			continue
		}
		vcCount++
		if pm.ModelID == "glm-5.3" {
			vcPM = &props.Database.PlanModels[i]
		}
		if pm.ModelID == "deepseek-v4.1-flash" || pm.ModelID == "deepseek-v4.1-flash-1017" {
			t.Fatalf("vc-pass must not include doc-only DeepSeek ID %q", pm.ModelID)
		}
	}
	if vcCount != 7 {
		t.Fatalf("vc-pass estimates = %d, want 7", vcCount)
	}
	if vcPM == nil || vcPM.MonthlyCreditsUSD != 100 || vcPM.EstPerMonth != nil || vcPM.EstPer5h != nil {
		t.Fatalf("unexpected vc-pass glm-5.3 estimate: %+v", vcPM)
	}
	foundVercelPricing := false
	vercelPricingCount := 0
	for _, pr := range props.Database.Pricing {
		if pr.ProviderID == "vercel" {
			vercelPricingCount++
			if pr.ModelID == "deepseek-v4.1-flash" || pr.ModelID == "deepseek-v4.1-flash-1017" {
				t.Fatalf("unexpected non-7 vercel pricing: %+v", pr)
			}
			if pr.ModelID == "glm-5.3" && pr.Input == 1.4 && pr.Output == 4.4 && pr.CacheRead == 0.26 {
				foundVercelPricing = true
			}
		}
	}
	if vercelPricingCount != 7 || !foundVercelPricing {
		t.Fatalf("expected 7 vercel pricing rows including glm-5.3: got %d rows (%+v)", vercelPricingCount, props.Database.Pricing)
	}
	foundOpenDesign := false
	for _, pm := range props.Database.PlanModels {
		if pm.PlanID == "od-go" && pm.ModelID == "deepseek-v4.1-flash-economy" {
			if pm.MonthlyCreditsUSD != 220 ||
				pm.EstPerWeek == nil || *pm.EstPerWeek != 266933 ||
				pm.EstPerMonth == nil || *pm.EstPerMonth != 1067732 ||
				pm.EstPer5h != nil || pm.BoostMultiple != nil || pm.BaseEstPerMonth != nil {
				t.Fatalf("unexpected od-go eco estimate: %+v", pm)
			}
			if pm.SourceURL == nil || *pm.SourceURL != crawl.OpenDesignPricingURL {
				t.Fatalf("od-go eco source_url = %v", pm.SourceURL)
			}
			foundOpenDesign = true
		}
	}
	if !foundOpenDesign {
		t.Fatalf("missing od-go deepseek-v4.1-flash-economy estimate")
	}
	var odKimiEcoPM *models.PlanModelEstimate
	for i := range props.Database.PlanModels {
		if props.Database.PlanModels[i].PlanID == "od-go" && props.Database.PlanModels[i].ModelID == "kimi-k3.2-flash-eco" {
			odKimiEcoPM = &props.Database.PlanModels[i]
		}
	}
	if odKimiEcoPM == nil || odKimiEcoPM.MonthlyCreditsUSD != 140 ||
		odKimiEcoPM.EstPerWeek == nil || *odKimiEcoPM.EstPerWeek != 173333 ||
		odKimiEcoPM.EstPerMonth == nil || *odKimiEcoPM.EstPerMonth != 693332 ||
		odKimiEcoPM.EstPer5h != nil {
		t.Fatalf("unexpected od-go kimi eco estimate: %+v", odKimiEcoPM)
	}
	var okLitePM *models.PlanModelEstimate
	for i := range props.Database.PlanModels {
		switch props.Database.PlanModels[i].PlanID + ":" + props.Database.PlanModels[i].ModelID {
		case "ok-go:glm-5":
			t.Fatalf("unexpected ok-go estimate after ok-go removal: %+v", props.Database.PlanModels[i])
		case "ok-lite:glm-5":
			okLitePM = &props.Database.PlanModels[i]
		}
	}
	if okLitePM == nil ||
		okLitePM.MonthlyCreditsUSD != 25 ||
		okLitePM.EstPerMonth == nil || *okLitePM.EstPerMonth != 840 ||
		okLitePM.EstPer5h == nil || *okLitePM.EstPer5h != 330 ||
		okLitePM.EstPerWeek != nil {
		t.Fatalf("unexpected ok-lite glm-5 estimate: %+v", okLitePM)
	}
	openDesignPricingCount := 0
	foundOpenDesignPricing := false
	foundKimiEcoPricing := false
	for _, pr := range props.Database.Pricing {
		if pr.ProviderID != "opendesign" {
			continue
		}
		openDesignPricingCount++
		if pr.ModelID == "deepseek-v4.1-flash-economy" && pr.Input == 0.3 && pr.Output == 1.2 && pr.CacheRead == 0.006 {
			foundOpenDesignPricing = true
		}
		if pr.ModelID == "kimi-k3.2-flash-eco" && pr.Input == 0.3 && pr.Output == 1.2 && pr.CacheRead == 0.006 {
			foundKimiEcoPricing = true
		}
	}
	if openDesignPricingCount != 18 || !foundOpenDesignPricing || !foundKimiEcoPricing {
		t.Fatalf("unexpected opendesign pricing rows: count=%d eco=%v kimiEco=%v", openDesignPricingCount, foundOpenDesignPricing, foundKimiEcoPricing)
	}
	foundRouterPlusPricing := false
	for _, pr := range props.Database.Pricing {
		if pr.ProviderID == "routerplus" && pr.ModelID == "deepseek-v4.1-flash-1214" &&
			pr.Tier == models.TierStandard && pr.Input == 0.30 && pr.Output == 1.20 && pr.CacheRead == 0.006 {
			foundRouterPlusPricing = true
		}
	}
	if !foundRouterPlusPricing {
		t.Fatalf("missing routerplus deepseek-v4.1-flash-1214 pricing: %+v", props.Database.Pricing)
	}
	var rpPM *models.PlanModelEstimate
	for i := range props.Database.PlanModels {
		pm := props.Database.PlanModels[i]
		if pm.PlanID == "rp-pass" && pm.ModelID == "deepseek-v4.1-flash-1214" {
			rpPM = &props.Database.PlanModels[i]
		}
	}
	if rpPM == nil || rpPM.MonthlyCreditsUSD != 125 || rpPM.EstPerMonth != nil ||
		rpPM.EstPer5h != nil || rpPM.EstPerWeek != nil ||
		rpPM.BoostMultiple != nil || rpPM.BaseEstPerMonth != nil {
		t.Fatalf("unexpected rp-pass estimate: %+v", rpPM)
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
	if len(res.Database.Models) != 24 || len(res.Database.PlanModels) != 30 {
		t.Fatalf("unexpected sync result: models=%d planModels=%d", len(res.Database.Models), len(res.Database.PlanModels))
	}

	loaded, err := plancomparison.From(ctx).LoadPageData(ctx, false)
	if err != nil {
		t.Fatalf("Package.LoadPageData via From: %v", err)
	}
	if len(loaded.Database.Models) != 24 || len(loaded.Database.PlanModels) != 30 {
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
	if len(refreshed.Database.Models) != 24 {
		t.Fatalf("len(Database.Models) = %d, want 24", len(refreshed.Database.Models))
	}
	pricingByKey := make(map[string]models.ModelPricing, len(refreshed.Database.Pricing))
	for _, p := range refreshed.Database.Pricing {
		pricingByKey[p.ProviderID+":"+p.ModelID] = p
	}
	if dsPricing, ok := pricingByKey["opencode:deepseek-v4.1-flash-1214"]; !ok ||
		dsPricing.Input != 0.15 || dsPricing.Output != 0.6 || dsPricing.CacheRead != 0.003 {
		t.Fatalf("unexpected opencode deepseek-v4.1-flash-1214 pricing: %+v", dsPricing)
	}
	if ccDSPricing, ok := pricingByKey["command-code:deepseek-v4.1-flash-1214"]; !ok || ccDSPricing.Input != 0.15 {
		t.Fatalf("unexpected command-code deepseek-v4.1-flash-1214 pricing: %+v", ccDSPricing)
	}
	estByKey := make(map[string]models.PlanModelEstimate, len(refreshed.Database.PlanModels))
	for _, e := range refreshed.Database.PlanModels {
		estByKey[e.PlanID+":"+e.ModelID] = e
	}
	if dsEst, ok := estByKey["oc-go:deepseek-v4.1-flash-1214"]; !ok ||
		dsEst.EstPer5h == nil || *dsEst.EstPer5h != 43300 ||
		dsEst.EstPerWeek == nil || *dsEst.EstPerWeek != 108000 ||
		dsEst.EstPerMonth == nil || *dsEst.EstPerMonth != 217000 {
		t.Fatalf("expected deepseek oc-go API-derived estimates (43300, 108000, 217000), got %+v", dsEst)
	}
	if cmdDSEst, ok := estByKey["cmd-go:deepseek-v4.1-flash-1214"]; !ok || cmdDSEst.EstPerMonth == nil || *cmdDSEst.EstPerMonth != 25600 {
		t.Fatalf("expected deepseek cmd-go estimates, got %+v", cmdDSEst)
	}
	if odEco, ok := estByKey["od-go:deepseek-v4.1-flash-economy"]; !ok ||
		odEco.MonthlyCreditsUSD != 225 ||
		odEco.EstPerWeek == nil || *odEco.EstPerWeek != 266933 ||
		odEco.EstPerMonth == nil || *odEco.EstPerMonth != 1067732 ||
		odEco.EstPer5h != nil {
		t.Fatalf("expected refreshed od-go eco credit 225 with native estimates, got %+v", odEco)
	}
	if odEcoPricing, ok := pricingByKey["opendesign:deepseek-v4.1-flash-economy"]; !ok || odEcoPricing.Input != 0.31 {
		t.Fatalf("expected refreshed opendesign eco input pricing 0.31, got %+v", odEcoPricing)
	}
	openDesignPricingCount := 0
	for _, pr := range refreshed.Database.Pricing {
		if pr.ProviderID == "opendesign" {
			openDesignPricingCount++
		}
	}
	if openDesignPricingCount != 18 {
		t.Fatalf("opendesign pricing rows after refresh = %d, want 18", openDesignPricingCount)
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
	if len(preserved.Database.Models) != 24 {
		t.Fatalf("expected 24 preserved models, got %d", len(preserved.Database.Models))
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
	if len(rolledBack.Database.Models) != 24 {
		t.Fatalf("expected 24 restored models, got %d", len(rolledBack.Database.Models))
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
	if len(migs) != 1 {
		t.Fatalf("len(Migrations) = %d, want 1", len(migs))
	}
	if migs[len(migs)-1].Name != "2026_12_29_000001_create_plan_comparison_tables" {
		t.Fatalf("last registered migration = %q, want 2026_12_29_000001_create_plan_comparison_tables", migs[len(migs)-1].Name)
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
		if props2.RefreshURL != "/p2/refresh" || len(props2.Database.Models) != 24 {
			t.Fatalf("client2 props = %+v, want RefreshURL=/p2/refresh and 24 models", props2)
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
			AssertErrorOutputContains("Synced 24 models")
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
		{name: "beta", path: "/beta", autoSync: "true", wantLen: 24},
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
	if len(refreshed.Database.Models) != 24 {
		t.Fatalf("expected opencode glm-5 plus 18 OpenDesign models persisted despite command-code failure, got %d", len(refreshed.Database.Models))
	}
	foundGLM := false
	for _, m := range refreshed.Database.Models {
		if m.ID == "glm-5" {
			foundGLM = true
		}
	}
	if !foundGLM {
		t.Fatalf("expected opencode model glm-5 persisted, got %+v", refreshed.Database.Models)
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
