package service_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"plancomparison/crawl"
	crawlcommandcode "plancomparison/crawl/commandcode"
	crawlopencode "plancomparison/crawl/opencode"
	crawlopenkodo "plancomparison/crawl/openkodo"
	"plancomparison/migrations"
	"plancomparison/models"
	"plancomparison/service"
	"plancomparison/store"
)

func openServiceTestDB(t *testing.T) (*db.DB, context.Context, *upstreamStub) {
	t.Helper()

	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite::memory:",
		"OTEL_SDK_DISABLED": "true",
		"CACHE_STORE":       "memory",
		"SESSION_DRIVER":    "memory",
	}), laraveltest.RefreshDatabase)

	ctx := client.Context()
	stub := &upstreamStub{handlers: map[string]mockResponse{}}
	stub.fake = httpclienttest.New(client).Respond("*", stub.answer())
	return db.From(ctx), ctx, stub
}

func newTestService(deps service.Dependencies) *service.Service {
	st := store.Store{}
	if deps.Store == nil {
		deps.Store = st
	}
	if deps.Snapshots == nil {
		deps.Snapshots = st
	}
	if deps.Loader == nil {
		deps.Loader = st
	}
	if len(deps.Providers) == 0 {
		fetcher := crawl.FrameworkFetcher{}
		deps.Providers = []service.ProviderSource{
			crawlopencode.New(fetcher),
			crawlcommandcode.New(fetcher),
			crawlopenkodo.New(fetcher),
		}
	}
	if deps.NewEnricher == nil {
		deps.NewEnricher = func(ctx context.Context) service.Enricher {
			return crawl.NewEnricher(ctx, crawl.FrameworkFetcher{})
		}
	}
	return service.New(deps)
}

type lockCall struct {
	key string
	ttl time.Duration
}

type mockLocker struct {
	mu              sync.Mutex
	execMu          sync.Mutex
	calls           []lockCall
	err             error
	onBeforeAcquire func()
}

func (l *mockLocker) WithLock(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) error) error {
	if l.onBeforeAcquire != nil {
		l.onBeforeAcquire()
	}

	l.execMu.Lock()
	defer l.execMu.Unlock()

	l.mu.Lock()
	l.calls = append(l.calls, lockCall{key: key, ttl: ttl})
	err := l.err
	l.mu.Unlock()

	if err != nil {
		return err
	}

	return fn(ctx)
}

type mockResponse struct {
	status int
	body   string
}

// upstreamStub serves mockResponse handlers through the framework httpclient
// fake; TotalCalls counts every request the fake actually served.
type upstreamStub struct {
	mu       sync.RWMutex
	handlers map[string]mockResponse
	fake     *httpclienttest.Fake
}

func (s *upstreamStub) SetHandlers(handlers map[string]mockResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()

	copied := make(map[string]mockResponse, len(handlers))
	for k, v := range handlers {
		copied[k] = v
	}
	s.handlers = copied
}

func (s *upstreamStub) TotalCalls() int {
	return len(s.fake.Sent())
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

func openCodeAPIBody(goUsage, plusUsage float64) string {
	return fmt.Sprintf(`{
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
				"go": {"monthly_usage": {"go": %v, "go-plus": %v}}
			}
		]
	}`, goUsage, plusUsage)
}

func validMockHandlers() map[string]mockResponse {
	apiBody := openCodeAPIBody(60, 240)
	openKodoModelsBody := `{"models":[{"code":"glm-5","name":"GLM-5","kind":"chat","is_active":true,"provider":"glm","context_window":204800,"max_output":131072,"capabilities":["text","reasoning"],"input_price_micros_per_mtok":1000000,"output_price_micros_per_mtok":3200000,"cached_input_price_micros_per_mtok":200000}]}`
	openKodoPlansBody := `{"plans":[{"code":"lite","price_cents":499,"included_credits_micros":40000000,"credits_per_5h_micros":10000000,"credits_per_week_micros":20000000},{"code":"go","price_cents":990,"included_credits_micros":120000000,"credits_per_5h_micros":18000000,"credits_per_week_micros":36000000}],"model_allowances":{"lite":{"glm-5":25000000},"go":{"glm-5":75000000}}}`
	return map[string]mockResponse{
		crawl.OpenCodeAPIURL:    {status: http.StatusOK, body: apiBody},
		crawl.CommandCodeGoURL:  {status: http.StatusOK, body: validCommandCodeHTML("zhipuai/glm-5", "GLM-5")},
		crawl.OpenKodoModelsURL: {status: http.StatusOK, body: openKodoModelsBody},
		crawl.OpenKodoPlansURL:  {status: http.StatusOK, body: openKodoPlansBody},
		crawl.AALeaderboardURL:  {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:      {status: http.StatusOK, body: `{}`},
	}
}

func validCommandCodeHTML(id, name string) string {
	flight := `5:["$","$L10",null,{"models":[` +
		`{"id":"` + id + `","slug":"` + id + `","name":"` + name + `","vendor":"Z.AI","minPlanName":"Go","contextWindow":204800,"caps":{"text":true,"vision":false,"reasoning":true},"releaseDate":"$undefined","intelligenceIndex":38.0,"deal":"$undefined","tiers":[{"rates":{"input":1.0,"output":3.2,"cacheRead":0.2}}],"timeOfDay":"$undefined"}` +
		`]}]` + "\n" +
		`6:["$","$L11",null,{"rows":[` +
		`{"name":"` + name + `","budgetUsd":10,"rates":{"inputCost":1.0,"outputCost":3.2,"cacheReadCost":0.2},"shape":{"inputTokens":800,"outputTokens":150,"cacheReadTokens":50000},"timeOfDay":"$undefined"}` +
		`],"fiveHourFraction":0.3,"weeklyFraction":0.6}]`
	escaped := strings.ReplaceAll(strings.ReplaceAll(flight, `"`, `\"`), "\n", `\n`)
	return `<html><script>self.__next_f.push([1,"` + escaped + `"])</script></html>`
}

func failingAPIHandlers() map[string]mockResponse {
	return map[string]mockResponse{
		crawl.OpenCodeAPIURL:    {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.CommandCodeGoURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoModelsURL: {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenKodoPlansURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.AALeaderboardURL:  {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.ModelsDevURL:      {status: http.StatusBadGateway, body: "bad gateway"},
	}
}

func TestLoadPageDataAutoSyncsWhenEmptyAndSkipsWhenPopulated(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return now },
	})

	first, err := svc.LoadPageData(ctx, true)
	if err != nil {
		t.Fatalf("first LoadPageData: %v", err)
	}
	if fetcher.TotalCalls() != 8 {
		t.Fatalf("expected 8 HTTP calls on initial sync, got %d", fetcher.TotalCalls())
	}
	if len(first.Database.Models) != 1 || first.Database.Models[0].ID != "glm-5" {
		t.Fatalf("unexpected models after sync: %+v", first.Database.Models)
	}
	if !first.Database.Models[0].SupportsReasoning {
		t.Fatalf("unexpected model metadata/capabilities: %+v", first.Database.Models[0])
	}
	if len(first.Database.Pricing) != 3 {
		t.Fatalf("unexpected pricing after sync: %+v", first.Database.Pricing)
	}
	if len(first.Database.PlanModels) != 5 {
		t.Fatalf("unexpected plan_models after sync: %+v", first.Database.PlanModels)
	}
	cmdPM := first.Database.PlanModels[0]
	if cmdPM.PlanID != "cmd-go" || cmdPM.ModelID != "glm-5" || cmdPM.EstPerMonth == nil || *cmdPM.EstPerMonth != 887 {
		t.Fatalf("unexpected cmd-go estimate: %+v", cmdPM)
	}
	pm := first.Database.PlanModels[1]
	if pm.PlanID != "oc-go" || pm.ModelID != "glm-5" ||
		pm.EstPer5h == nil || *pm.EstPer5h != 822 ||
		pm.EstPerWeek == nil || *pm.EstPerWeek != 2060 ||
		pm.EstPerMonth == nil || *pm.EstPerMonth != 4110 {
		t.Fatalf("expected oc-go API-derived estimates (822, 2060, 4110), got %+v", pm)
	}
	plusPM := first.Database.PlanModels[2]
	if plusPM.PlanID != "oc-go-plus" || plusPM.ModelID != "glm-5" ||
		plusPM.MonthlyCreditsUSD != 240 ||
		plusPM.EstPer5h == nil || *plusPM.EstPer5h != 3290 ||
		plusPM.EstPerWeek == nil || *plusPM.EstPerWeek != 8220 ||
		plusPM.EstPerMonth == nil || *plusPM.EstPerMonth != 16400 {
		t.Fatalf("expected oc-go-plus API-derived estimates (3290, 8220, 16400), got %+v", plusPM)
	}
	okGoPM := first.Database.PlanModels[3]
	if okGoPM.PlanID != "ok-go" || okGoPM.ModelID != "glm-5" ||
		okGoPM.MonthlyCreditsUSD != 75 ||
		okGoPM.EstPer5h == nil || *okGoPM.EstPer5h != 600 ||
		okGoPM.EstPerWeek == nil || *okGoPM.EstPerWeek != 1200 ||
		okGoPM.EstPerMonth == nil || *okGoPM.EstPerMonth != 2500 {
		t.Fatalf("expected ok-go estimates (600, 1200, 2500) and credits 75, got %+v", okGoPM)
	}
	okLitePM := first.Database.PlanModels[4]
	if okLitePM.PlanID != "ok-lite" || okLitePM.ModelID != "glm-5" ||
		okLitePM.MonthlyCreditsUSD != 25 ||
		okLitePM.EstPer5h == nil || *okLitePM.EstPer5h != 330 ||
		okLitePM.EstPerWeek == nil || *okLitePM.EstPerWeek != 670 ||
		okLitePM.EstPerMonth == nil || *okLitePM.EstPerMonth != 840 {
		t.Fatalf("expected ok-lite estimates (330, 670, 840) and credits 25, got %+v", okLitePM)
	}
	if first.FetchedAt != "2026-12-04T12:00:00Z" {
		t.Fatalf("FetchedAt = %q, want 2026-12-04T12:00:00Z", first.FetchedAt)
	}
	if first.RolledBack {
		t.Fatalf("expected RolledBack = false, got true")
	}
	if first.SyncError != nil {
		t.Fatalf("expected SyncError = nil, got %q", *first.SyncError)
	}

	if len(locker.calls) != 1 || locker.calls[0].key != "plancomparison:sync" || locker.calls[0].ttl != 3*time.Minute {
		t.Fatalf("unexpected lock calls: %+v", locker.calls)
	}

	callsBeforeSecond := fetcher.TotalCalls()
	second, err := svc.LoadPageData(ctx, true)
	if err != nil {
		t.Fatalf("second LoadPageData: %v", err)
	}
	if fetcher.TotalCalls() != callsBeforeSecond {
		t.Fatalf("expected 0 HTTP calls on populated DB, got %d new calls", fetcher.TotalCalls()-callsBeforeSecond)
	}
	if len(second.Database.Models) != 1 || second.Database.Models[0].ID != "glm-5" {
		t.Fatalf("unexpected models on second load: %+v", second.Database.Models)
	}
	if second.FetchedAt != "2026-12-04T12:00:00Z" {
		t.Fatalf("second FetchedAt = %q, want 2026-12-04T12:00:00Z", second.FetchedAt)
	}
}

func TestLoadPageDataWithoutAutoSyncReturnsEmptyWhenDBIsEmpty(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
	})

	res, err := svc.LoadPageData(ctx, false)
	if err != nil {
		t.Fatalf("LoadPageData(false): %v", err)
	}
	if fetcher.TotalCalls() != 0 {
		t.Fatalf("expected 0 HTTP calls, got %d", fetcher.TotalCalls())
	}
	if res.FetchedAt != "" {
		t.Fatalf("expected empty FetchedAt, got %q", res.FetchedAt)
	}
	if len(res.Database.Models) != 0 || len(res.Database.PlanModels) != 0 {
		t.Fatalf("expected empty database payload, got %+v", res.Database)
	}
}

func TestSyncPreservesExistingDataOnCrawlFailure(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	currentTime := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return currentTime },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	fetcher.SetHandlers(failingAPIHandlers())
	currentTime = currentTime.Add(time.Hour)

	res, err := svc.Sync(ctx)
	if err == nil {
		t.Fatalf("expected Sync error on 502 response, got nil")
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "502") {
		t.Fatalf("expected SyncError mentioning 502, got %v", res.SyncError)
	}
	if res.FetchedAt != "2026-12-04T10:00:00Z" {
		t.Fatalf("FetchedAt = %q, want 2026-12-04T10:00:00Z", res.FetchedAt)
	}
	if res.RolledBack {
		t.Fatalf("expected RolledBack = false when preserving existing rows")
	}
	if len(res.Database.Models) != 1 || res.Database.Models[0].ID != "glm-5" {
		t.Fatalf("expected existing model preserved in result, got %+v", res.Database.Models)
	}

	callsAfterFail := fetcher.TotalCalls()
	loaded, loadErr := svc.LoadPageData(ctx, true)
	if loadErr != nil {
		t.Fatalf("LoadPageData after failed sync: %v", loadErr)
	}
	if fetcher.TotalCalls() != callsAfterFail {
		t.Fatalf("expected LoadPageData not to trigger HTTP when DB still populated")
	}
	if len(loaded.Database.Models) != 1 || len(loaded.Database.PlanModels) != 5 {
		t.Fatalf("expected intact DB rows via LoadPageData, got %+v", loaded.Database)
	}
}

func TestSyncRollsBackToLatestSnapshotWhenEmptyAndCrawlFails(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	t1 := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	currentTime := t1

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return currentTime },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	// Simulate emptied relational tables while snapshot v1 remains in plan_comparison_plan_snapshots.
	for _, stmt := range []string{
		"DELETE FROM plan_comparison_plan_model_estimates",
		"DELETE FROM plan_comparison_model_pricing",
		"DELETE FROM plan_comparison_models",
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	fetcher.SetHandlers(failingAPIHandlers())
	currentTime = t1.Add(30 * time.Minute)

	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("expected rollback to succeed without error, got %v", err)
	}
	if !res.RolledBack {
		t.Fatalf("expected RolledBack = true, got false")
	}
	if res.SyncError != nil {
		t.Fatalf("expected SyncError = nil on rollback, got %q", *res.SyncError)
	}
	if res.FetchedAt != "2026-12-04T09:30:00Z" {
		t.Fatalf("FetchedAt = %q, want 2026-12-04T09:30:00Z", res.FetchedAt)
	}
	if len(res.Database.Models) != 1 || res.Database.Models[0].ID != "glm-5" {
		t.Fatalf("expected restored model glm-5, got %+v", res.Database.Models)
	}
	if len(res.Database.PlanModels) != 5 || res.Database.PlanModels[1].ModelID != "glm-5" {
		t.Fatalf("expected restored plan_model_estimates, got %+v", res.Database.PlanModels)
	}

	var estCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plan_model_estimates").Scan(&estCount); err != nil {
		t.Fatalf("count estimates: %v", err)
	}
	if estCount != 5 {
		t.Fatalf("expected 5 estimates restored in database, got %d", estCount)
	}
}

func TestSyncFailsWhenEmptyAndNoSnapshotExists(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(failingAPIHandlers())

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
	})

	res, err := svc.Sync(ctx)
	if err == nil {
		t.Fatalf("expected error when DB is empty and no snapshot exists")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("expected crawl error (502), got %v", err)
	}
	if res.FetchedAt != "" {
		t.Fatalf("expected empty FetchedAt, got %q", res.FetchedAt)
	}
	if res.RolledBack {
		t.Fatalf("expected RolledBack = false")
	}
	if len(res.Database.Models) != 0 {
		t.Fatalf("expected empty models, got %+v", res.Database.Models)
	}
}

func TestSyncHandlesBuildFailureWhenEmptyAndSnapshotExists(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	t1 := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return t1 },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "DELETE FROM plan_comparison_plan_model_estimates"); err != nil {
		t.Fatalf("delete estimates: %v", err)
	}

	// Both OpenCode and Command Code return empty payloads -> ErrEmptyCrawlResult across all providers.
	handlers := validMockHandlers()
	handlers[crawl.OpenCodeAPIURL] = mockResponse{status: http.StatusOK, body: `{"object":"list","data":[]}`}
	handlers[crawl.CommandCodeGoURL] = mockResponse{status: http.StatusOK, body: `<html><body>empty</body></html>`}
	handlers[crawl.OpenKodoPlansURL] = mockResponse{status: http.StatusOK, body: `{"plans":[],"model_allowances":{"lite":{}}}`}
	fetcher.SetHandlers(handlers)

	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("expected rollback on empty crawl result, got %v", err)
	}
	if !res.RolledBack {
		t.Fatalf("expected RolledBack = true")
	}
	if len(res.Database.Models) != 1 || len(res.Database.PlanModels) != 5 {
		t.Fatalf("expected restored models and estimates, got %+v", res.Database)
	}
}

func TestLoadPageDataConcurrentColdStartSingleSync(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)

	const workers = 3
	var barrier sync.WaitGroup
	barrier.Add(workers)
	locker := &mockLocker{
		onBeforeAcquire: func() {
			barrier.Done()
			barrier.Wait()
		},
	}
	fetcher.SetHandlers(validMockHandlers())
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return now },
	})

	results := make([]models.SyncResult, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.LoadPageData(ctx, true)
		}(i)
	}
	wg.Wait()

	for i := range workers {
		if errs[i] != nil {
			t.Fatalf("worker %d LoadPageData error: %v", i, errs[i])
		}
		if results[i].SyncError != nil {
			t.Fatalf("worker %d unexpected SyncError: %q", i, *results[i].SyncError)
		}
		if results[i].FetchedAt != "2026-12-04T12:00:00Z" {
			t.Fatalf("worker %d FetchedAt = %q, want 2026-12-04T12:00:00Z", i, results[i].FetchedAt)
		}
		if len(results[i].Database.Models) != 1 || results[i].Database.Models[0].ID != "glm-5" {
			t.Fatalf("worker %d unexpected models: %+v", i, results[i].Database.Models)
		}
		if len(results[i].Database.PlanModels) != 5 ||
			results[i].Database.PlanModels[1].EstPerMonth == nil ||
			*results[i].Database.PlanModels[1].EstPerMonth != 4110 ||
			results[i].Database.PlanModels[2].EstPerMonth == nil ||
			*results[i].Database.PlanModels[2].EstPerMonth != 16400 {
			t.Fatalf("worker %d unexpected plan_models: %+v", i, results[i].Database.PlanModels)
		}
	}

	if len(locker.calls) != workers {
		t.Fatalf("expected all %d workers to enter WithLock after outer check, got %d calls", workers, len(locker.calls))
	}
	if fetcher.TotalCalls() != 8 {
		t.Fatalf("expected exactly 1 upstream fetch batch (8 HTTP calls), got %d", fetcher.TotalCalls())
	}

	var snapCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plan_snapshots").Scan(&snapCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 1 {
		t.Fatalf("expected 1 snapshot on cold start, got %d", snapCount)
	}
}

func TestSyncRunsProvidersSequentiallyAndHandlesPartialFailure(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	t1 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	current := t1

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return current },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	// Second sync: opencode succeeds with updated estimates; command-code returns 500.
	partialHandlers := validMockHandlers()
	partialHandlers[crawl.OpenCodeAPIURL] = mockResponse{
		status: http.StatusOK,
		body:   openCodeAPIBody(120, 480),
	}
	partialHandlers[crawl.CommandCodeGoURL] = mockResponse{status: http.StatusInternalServerError, body: "upstream down"}
	fetcher.SetHandlers(partialHandlers)
	current = t1.Add(time.Hour)

	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("expected err == nil on partial failure when at least one provider succeeds, got %v", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "500") {
		t.Fatalf("expected SyncError containing 500 for command-code failure, got %v", res.SyncError)
	}
	if res.RolledBack {
		t.Fatalf("expected RolledBack = false on partial success")
	}

	byPlan := make(map[string]float64, len(res.Database.PlanModels))
	for _, pm := range res.Database.PlanModels {
		if pm.EstPerMonth != nil {
			byPlan[pm.PlanID] = *pm.EstPerMonth
		}
	}
	if byPlan["oc-go"] != 8200 || byPlan["oc-go-plus"] != 32900 {
		t.Fatalf("expected updated opencode estimates, got %+v", byPlan)
	}
	if byPlan["cmd-go"] != 887 {
		t.Fatalf("expected existing cmd-go estimate preserved at 887, got %+v", byPlan)
	}

	var snapCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_comparison_plan_snapshots").Scan(&snapCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 2 {
		t.Fatalf("expected 2 total snapshots (one per Sync), got %d", snapCount)
	}
}

func TestSyncOpenKodoStepResolvesExistingModelAndPartialFailure(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	t1 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	current := t1

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return current },
	})

	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("initial Sync: %v", err)
	}
	if res.SyncError != nil {
		t.Fatalf("expected SyncError nil on full success, got %q", *res.SyncError)
	}
	if len(res.Database.Models) != 1 {
		t.Fatalf("expected OpenKodo plans to resolve into the existing glm-5 model only, got %+v", res.Database.Models)
	}
	var okLitePM, okGoPM *models.PlanModelEstimate
	for i := range res.Database.PlanModels {
		switch res.Database.PlanModels[i].PlanID {
		case "ok-lite":
			okLitePM = &res.Database.PlanModels[i]
		case "ok-go":
			okGoPM = &res.Database.PlanModels[i]
		}
	}
	if okLitePM == nil || okLitePM.ModelID != "glm-5" {
		t.Fatalf("expected ok-lite estimate for glm-5, got %+v", res.Database.PlanModels)
	}
	if okLitePM.EstPerMonth == nil || *okLitePM.EstPerMonth != 840 {
		t.Fatalf("ok-lite EstPerMonth = %v, want 840", okLitePM.EstPerMonth)
	}
	if okLitePM.EstPer5h == nil || *okLitePM.EstPer5h != 330 {
		t.Fatalf("ok-lite EstPer5h = %v, want 330", okLitePM.EstPer5h)
	}
	if okLitePM.MonthlyCreditsUSD != 25 {
		t.Fatalf("ok-lite MonthlyCreditsUSD = %v, want 25", okLitePM.MonthlyCreditsUSD)
	}
	if okGoPM == nil || okGoPM.ModelID != "glm-5" {
		t.Fatalf("expected ok-go estimate for glm-5, got %+v", res.Database.PlanModels)
	}
	if okGoPM.EstPerMonth == nil || *okGoPM.EstPerMonth != 2500 {
		t.Fatalf("ok-go EstPerMonth = %v, want 2500", okGoPM.EstPerMonth)
	}
	if okGoPM.EstPer5h == nil || *okGoPM.EstPer5h != 600 {
		t.Fatalf("ok-go EstPer5h = %v, want 600", okGoPM.EstPer5h)
	}
	if okGoPM.EstPerWeek == nil || *okGoPM.EstPerWeek != 1200 {
		t.Fatalf("ok-go EstPerWeek = %v, want 1200", okGoPM.EstPerWeek)
	}
	if okGoPM.MonthlyCreditsUSD != 75 {
		t.Fatalf("ok-go MonthlyCreditsUSD = %v, want 75", okGoPM.MonthlyCreditsUSD)
	}

	partialHandlers := validMockHandlers()
	partialHandlers[crawl.OpenKodoPlansURL] = mockResponse{status: http.StatusInternalServerError, body: "upstream down"}
	fetcher.SetHandlers(partialHandlers)
	current = t1.Add(time.Hour)

	res, err = svc.Sync(ctx)
	if err != nil {
		t.Fatalf("expected err == nil on openkodo partial failure, got %v", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "openkodo") {
		t.Fatalf("expected SyncError mentioning openkodo, got %v", res.SyncError)
	}
	if *res.SyncError == "" || res.RolledBack {
		t.Fatalf("expected non-rolled-back partial success, got %+v", res)
	}
	foundLite, foundGo := false, false
	for _, pm := range res.Database.PlanModels {
		if pm.PlanID == "ok-lite" && pm.ModelID == "glm-5" && pm.EstPerMonth != nil && *pm.EstPerMonth == 840 {
			foundLite = true
		}
		if pm.PlanID == "ok-go" && pm.ModelID == "glm-5" && pm.EstPerMonth != nil && *pm.EstPerMonth == 2500 {
			foundGo = true
		}
	}
	if !foundLite || !foundGo {
		t.Fatalf("expected existing ok-lite and ok-go estimates preserved, got %+v", res.Database.PlanModels)
	}
}

func TestLoadPageDataAutoSyncUsesHasAnyDefaultPlanEstimates(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)
	locker := &mockLocker{}
	fetcher.SetHandlers(validMockHandlers())
	t1 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	svc := newTestService(service.Dependencies{
		Locker: locker,
		Clock:  func(context.Context) time.Time { return t1 },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM plan_comparison_plan_model_estimates WHERE plan_id = 'cmd-go'`); err != nil {
		t.Fatalf("delete cmd-go estimates: %v", err)
	}

	callsBefore := fetcher.TotalCalls()
	res, err := svc.LoadPageData(ctx, true)
	if err != nil {
		t.Fatalf("LoadPageData: %v", err)
	}
	if fetcher.TotalCalls() != callsBefore {
		t.Fatalf("expected 0 HTTP calls when oc-go/oc-go-plus estimates still exist, got %d new calls", fetcher.TotalCalls()-callsBefore)
	}
	if len(res.Database.PlanModels) != 4 {
		t.Fatalf("expected 4 remaining estimates, got %d", len(res.Database.PlanModels))
	}
}

func TestSyncReturnsCachedDataWhenLockTimesOut(t *testing.T) {
	_, ctx, fetcher := openServiceTestDB(t)
	fetcher.SetHandlers(validMockHandlers())
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clock := func(context.Context) time.Time { return now }

	svc := newTestService(service.Dependencies{Locker: &mockLocker{}, Clock: clock})
	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	timeoutSvc := newTestService(service.Dependencies{
		Locker: &mockLocker{err: fmt.Errorf("cluster busy: %w", service.ErrLockTimeout)},
		Clock:  clock,
	})
	res, err := timeoutSvc.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync with busy lock: %v, want cached data + warning", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "already in progress") {
		t.Fatalf("expected SyncError about in-progress sync, got %v", res.SyncError)
	}
	if len(res.Database.Models) != 1 || res.Database.Models[0].ID != "glm-5" {
		t.Fatalf("expected cached glm-5 model, got %+v", res.Database.Models)
	}
}

func multiModelHandlers(ids []string) map[string]mockResponse {
	var api strings.Builder
	api.WriteString(`{"object":"list","data":[`)
	for i, id := range ids {
		if i > 0 {
			api.WriteString(",")
		}
		name := "Model " + strings.ToUpper(id[len(id)-1:])
		api.WriteString(`{"id":"` + id + `","type":"chat","name":"` + name + `",` +
			`"cost":{"text":{"input":{"price":1.0,"cache":{"read":0.2}},"output":{"price":3.2}}},` +
			`"limit":{"context":204800,"output":131072},` +
			`"modalities":{"input":["text"]},"capabilities":{"reasoning":{"supported":true}},` +
			`"go":{"monthly_usage":{"go":60,"go-plus":240}}}`)
	}
	api.WriteString(`]}`)

	return map[string]mockResponse{
		crawl.OpenCodeAPIURL:   {status: http.StatusOK, body: api.String()},
		crawl.CommandCodeGoURL: {status: http.StatusOK, body: validCommandCodeHTML("m-a", "Model A")},
		crawl.AALeaderboardURL: {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:     {status: http.StatusOK, body: `{}`},
	}
}

func TestSyncKeepsExistingDataWhenProviderCatalogCollapses(t *testing.T) {
	conn, ctx, fetcher := openServiceTestDB(t)
	fetcher.SetHandlers(multiModelHandlers([]string{"m-a", "m-b", "m-c"}))
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	svc := newTestService(service.Dependencies{
		Locker: &mockLocker{},
		Clock:  func(context.Context) time.Time { return now },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}
	var ocCount int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM plan_comparison_plan_model_estimates WHERE plan_id = 'oc-go'`).Scan(&ocCount); err != nil {
		t.Fatalf("count oc-go estimates: %v", err)
	}
	if ocCount != 3 {
		t.Fatalf("expected 3 oc-go estimates after initial sync, got %d", ocCount)
	}

	// Upstream now publishes only one of the three OpenCode models.
	fetcher.SetHandlers(multiModelHandlers([]string{"m-a"}))
	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "keeping existing data") {
		t.Fatalf("expected SyncError about keeping existing data, got %v", res.SyncError)
	}
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM plan_comparison_plan_model_estimates WHERE plan_id = 'oc-go'`).Scan(&ocCount); err != nil {
		t.Fatalf("count oc-go estimates after collapse: %v", err)
	}
	if ocCount != 3 {
		t.Fatalf("expected oc-go estimates preserved at 3, got %d", ocCount)
	}
	if len(res.Database.Models) != 3 {
		t.Fatalf("expected all 3 models preserved, got %+v", res.Database.Models)
	}
}
