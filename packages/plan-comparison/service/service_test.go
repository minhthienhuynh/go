package service_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"plancomparison/crawl"
	"plancomparison/migrations"
	"plancomparison/models"
	"plancomparison/service"
)

func openTestDB(t *testing.T) (*db.DB, context.Context) {
	t.Helper()

	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})

	ctx := conn.Context(context.Background())
	for _, m := range migrations.All {
		if err := m.Run(ctx); err != nil {
			t.Fatalf("run migration %s: %v", m.Name, err)
		}
	}

	return conn, ctx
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
	err    error
}

type mockFetcher struct {
	mu       sync.Mutex
	handlers map[string]mockResponse
	calls    map[string]int
}

func newMockFetcher(handlers map[string]mockResponse) *mockFetcher {
	return &mockFetcher{
		handlers: handlers,
		calls:    make(map[string]int),
	}
}

func (m *mockFetcher) SetHandlers(handlers map[string]mockResponse) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers = handlers
}

func (m *mockFetcher) TotalCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, c := range m.calls {
		total += c
	}
	return total
}

func (m *mockFetcher) fetch(_ context.Context, url, _ string) (int, []byte, error) {
	m.mu.Lock()
	m.calls[url]++
	spec, ok := m.handlers[url]
	m.mu.Unlock()

	if !ok {
		return http.StatusNotFound, []byte("not found"), nil
	}
	if spec.err != nil {
		return 0, nil, spec.err
	}
	return spec.status, []byte(spec.body), nil
}

func validMockHandlers() map[string]mockResponse {
	apiBody := `{
		"object": "list",
		"data": [
			{
				"id": "glm-5",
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
	return map[string]mockResponse{
		crawl.OpenCodeAPIURL:     {status: http.StatusOK, body: apiBody},
		crawl.OpenCodeConsoleURL: {status: http.StatusOK, body: consoleHTML},
		crawl.AALeaderboardURL:   {status: http.StatusOK, body: `{}`},
		crawl.ModelsDevURL:       {status: http.StatusOK, body: `{}`},
	}
}

func failingAPIHandlers() map[string]mockResponse {
	return map[string]mockResponse{
		crawl.OpenCodeAPIURL:     {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.OpenCodeConsoleURL: {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.AALeaderboardURL:   {status: http.StatusBadGateway, body: "bad gateway"},
		crawl.ModelsDevURL:       {status: http.StatusBadGateway, body: "bad gateway"},
	}
}

func TestLoadPageDataAutoSyncsWhenEmptyAndSkipsWhenPopulated(t *testing.T) {
	_, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(validMockHandlers())
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
		Clock:  func(context.Context) time.Time { return now },
	})

	first, err := svc.LoadPageData(ctx, true)
	if err != nil {
		t.Fatalf("first LoadPageData: %v", err)
	}
	if fetcher.TotalCalls() != 4 {
		t.Fatalf("expected 4 HTTP calls on initial sync, got %d", fetcher.TotalCalls())
	}
	if len(first.Database.Models) != 1 || first.Database.Models[0].ID != "glm-5" {
		t.Fatalf("unexpected models after sync: %+v", first.Database.Models)
	}
	if first.Database.Models[0].Vendor == nil || *first.Database.Models[0].Vendor != "Z.ai" || !first.Database.Models[0].SupportsReasoning {
		t.Fatalf("unexpected model metadata/capabilities: %+v", first.Database.Models[0])
	}
	if len(first.Database.Pricing) != 1 ||
		first.Database.Pricing[0].Input != 1.0 ||
		first.Database.Pricing[0].Output != 3.2 ||
		first.Database.Pricing[0].CacheRead != 0.2 {
		t.Fatalf("unexpected pricing after sync: %+v", first.Database.Pricing)
	}
	if len(first.Database.PlanModels) != 2 {
		t.Fatalf("unexpected plan_models after sync: %+v", first.Database.PlanModels)
	}
	pm := first.Database.PlanModels[0]
	if pm.PlanID != "oc-go" || pm.ModelID != "glm-5" ||
		pm.EstPer5h == nil || *pm.EstPer5h != 1800 ||
		pm.EstPerWeek == nil || *pm.EstPerWeek != 4500 ||
		pm.EstPerMonth == nil || *pm.EstPerMonth != 9000 {
		t.Fatalf("expected oc-go console-derived estimates (1800, 4500, 9000), got %+v", pm)
	}
	plusPM := first.Database.PlanModels[1]
	if plusPM.PlanID != "oc-go-plus" || plusPM.ModelID != "glm-5" ||
		plusPM.MonthlyCreditsUSD != 240 ||
		plusPM.EstPer5h == nil || *plusPM.EstPer5h != 7200 ||
		plusPM.EstPerWeek == nil || *plusPM.EstPerWeek != 18000 ||
		plusPM.EstPerMonth == nil || *plusPM.EstPerMonth != 36000 {
		t.Fatalf("expected oc-go-plus console-derived estimates (7200, 18000, 36000), got %+v", plusPM)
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

	if len(locker.calls) != 1 || locker.calls[0].key != "plancomparison:sync" || locker.calls[0].ttl != 2*time.Minute {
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
	_, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(validMockHandlers())

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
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
	_, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(validMockHandlers())
	currentTime := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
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
	if len(loaded.Database.Models) != 1 || len(loaded.Database.PlanModels) != 2 {
		t.Fatalf("expected intact DB rows via LoadPageData, got %+v", loaded.Database)
	}
}

func TestSyncRollsBackToLatestSnapshotWhenEmptyAndCrawlFails(t *testing.T) {
	conn, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(validMockHandlers())
	t1 := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	currentTime := t1

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
		Clock:  func(context.Context) time.Time { return currentTime },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}

	// Simulate emptied relational tables while snapshot v1 remains in plan_snapshots.
	for _, stmt := range []string{
		"DELETE FROM plan_model_estimates",
		"DELETE FROM model_pricing",
		"DELETE FROM models",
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
	if len(res.Database.PlanModels) != 2 || res.Database.PlanModels[0].ModelID != "glm-5" {
		t.Fatalf("expected restored plan_model_estimates, got %+v", res.Database.PlanModels)
	}

	var estCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_model_estimates").Scan(&estCount); err != nil {
		t.Fatalf("count estimates: %v", err)
	}
	if estCount != 2 {
		t.Fatalf("expected 2 estimates restored in database, got %d", estCount)
	}
}

func TestSyncFailsWhenEmptyAndNoSnapshotExists(t *testing.T) {
	_, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(failingAPIHandlers())

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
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
	conn, ctx := openTestDB(t)
	locker := &mockLocker{}
	fetcher := newMockFetcher(validMockHandlers())
	t1 := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
		Clock:  func(context.Context) time.Time { return t1 },
	})

	if _, err := svc.Sync(ctx); err != nil {
		t.Fatalf("initial Sync: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "DELETE FROM plan_model_estimates"); err != nil {
		t.Fatalf("delete estimates: %v", err)
	}

	// OpenCode API returns 200 OK with empty data -> BuildOpenCodeDatabase returns ErrEmptyCrawlResult.
	handlers := validMockHandlers()
	handlers[crawl.OpenCodeAPIURL] = mockResponse{status: http.StatusOK, body: `{"object":"list","data":[]}`}
	fetcher.SetHandlers(handlers)

	res, err := svc.Sync(ctx)
	if err != nil {
		t.Fatalf("expected rollback on empty crawl result, got %v", err)
	}
	if !res.RolledBack {
		t.Fatalf("expected RolledBack = true")
	}
	if len(res.Database.Models) != 1 || len(res.Database.PlanModels) != 2 {
		t.Fatalf("expected restored models and estimates, got %+v", res.Database)
	}
}

func TestLoadPageDataConcurrentColdStartSingleSync(t *testing.T) {
	conn, ctx := openTestDB(t)

	const workers = 3
	var barrier sync.WaitGroup
	barrier.Add(workers)
	locker := &mockLocker{
		onBeforeAcquire: func() {
			barrier.Done()
			barrier.Wait()
		},
	}
	fetcher := newMockFetcher(validMockHandlers())
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	svc := service.New(service.Dependencies{
		Locker: locker,
		Fetch:  fetcher.fetch,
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
		if len(results[i].Database.PlanModels) != 2 ||
			results[i].Database.PlanModels[0].EstPerMonth == nil ||
			*results[i].Database.PlanModels[0].EstPerMonth != 9000 ||
			results[i].Database.PlanModels[1].EstPerMonth == nil ||
			*results[i].Database.PlanModels[1].EstPerMonth != 36000 {
			t.Fatalf("worker %d unexpected plan_models: %+v", i, results[i].Database.PlanModels)
		}
	}

	if len(locker.calls) != workers {
		t.Fatalf("expected all %d workers to enter WithLock after outer check, got %d calls", workers, len(locker.calls))
	}
	if fetcher.TotalCalls() != 4 {
		t.Fatalf("expected exactly 1 upstream fetch batch (4 HTTP calls), got %d", fetcher.TotalCalls())
	}

	var snapCount int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_snapshots").Scan(&snapCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 1 {
		t.Fatalf("expected 1 snapshot on cold start, got %d", snapCount)
	}
}
