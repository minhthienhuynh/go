package service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"plancomparison/crawl"
	crawlcommandcode "plancomparison/crawl/commandcode"
	crawlopencode "plancomparison/crawl/opencode"
	crawlopendesign "plancomparison/crawl/opendesign"
	crawlopenkodo "plancomparison/crawl/openkodo"
	crawlrouterplus "plancomparison/crawl/routerplus"
	crawltokenharbor "plancomparison/crawl/tokenharbor"
	crawlvercel "plancomparison/crawl/vercel"
	"plancomparison/internal/testutil"
	"plancomparison/models"
	"plancomparison/service"
)

type fakeSource struct {
	id            string
	authoritative bool
	data          models.ProviderSyncData
	err           error
	calls         int
}

func (s *fakeSource) ID() string          { return s.id }
func (s *fakeSource) Authoritative() bool { return s.authoritative }
func (s *fakeSource) Build(context.Context, time.Time) (models.ProviderSyncData, error) {
	s.calls++
	return s.data, s.err
}

type fakeStore struct {
	count     int
	counts    map[string]int
	countErr  error
	saveErr   error
	savedIDs  []string
	savedAuth []bool
}

func (s *fakeStore) SaveProviderPayload(_ context.Context, payload models.DatabasePayload, authoritative bool, _ time.Time) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.savedIDs = append(s.savedIDs, payload.Providers[0].ID)
	s.savedAuth = append(s.savedAuth, authoritative)
	return nil
}

func (s *fakeStore) CountPlanEstimates(_ context.Context, planIDs []string) (int, error) {
	if len(planIDs) == 1 && s.counts != nil {
		if count, ok := s.counts[planIDs[0]]; ok {
			return count, s.countErr
		}
	}
	return s.count, s.countErr
}

type fakeSnapshots struct {
	finalizePayload models.DatabasePayload
	finalizeSnap    *models.PlanSnapshot
	finalizeErr     error
	restorePayload  models.DatabasePayload
	restoreSnap     *models.PlanSnapshot
	restoreErr      error
}

func (s *fakeSnapshots) FinalizeSync(context.Context, time.Time) (models.DatabasePayload, *models.PlanSnapshot, error) {
	return s.finalizePayload, s.finalizeSnap, s.finalizeErr
}

func (s *fakeSnapshots) RestoreLatestSnapshot(context.Context, time.Time) (models.DatabasePayload, *models.PlanSnapshot, error) {
	return s.restorePayload, s.restoreSnap, s.restoreErr
}

type fakeLoader struct {
	payload  models.DatabasePayload
	snap     *models.PlanSnapshot
	hasEst   map[string]bool
	ensureOK bool
}

func (l *fakeLoader) LoadDatabase(context.Context) (models.DatabasePayload, *models.PlanSnapshot, error) {
	return l.payload, l.snap, nil
}

func (l *fakeLoader) HasEstimates(_ context.Context, planID string) (bool, error) {
	return l.hasEst[planID], nil
}

func (l *fakeLoader) EnsureSeeded(context.Context, time.Time) error { return nil }

type fakeEnricher struct{ calls int }

func (e *fakeEnricher) Enrich(data models.ProviderSyncData) models.ProviderSyncData {
	e.calls++
	data.Provider.Name += "+enriched"
	return data
}

func orchNow() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }

func orchData(providerID, planID string, estPerMonth float64) models.ProviderSyncData {
	est := estPerMonth
	return models.ProviderSyncData{
		Provider: models.Provider{ID: providerID, Name: providerID},
		Plans:    []models.Plan{{ID: planID, ProviderID: providerID, Name: planID}},
		Models:   []models.AIModel{{ID: "m1", Name: "M1", SupportsText: true}},
		PlanModels: []models.PlanModelEstimate{{
			PlanID: planID, ModelID: "m1", MonthlyCreditsUSD: 10, EstPerMonth: &est,
		}},
	}
}

func orchService(providers []service.ProviderSource, st *fakeStore, snaps *fakeSnapshots, loader *fakeLoader, enricher *fakeEnricher) *service.Service {
	return service.New(service.Dependencies{
		Locker:    &mockLocker{},
		Clock:     func(context.Context) time.Time { return orchNow() },
		Store:     st,
		Snapshots: snaps,
		Loader:    loader,
		Providers: providers,
		NewEnricher: func(context.Context) service.Enricher {
			if enricher != nil {
				return enricher
			}
			return &fakeEnricher{}
		},
	})
}

func TestSyncPartialFailurePreservesSuccessfulProviders(t *testing.T) {
	good1 := &fakeSource{id: "good-one", data: orchData("good-one", "p1", 100)}
	bad := &fakeSource{id: "bad-one", err: errors.New("upstream down")}
	good2 := &fakeSource{id: "good-two", authoritative: true, data: orchData("good-two", "p2", 200)}
	st := &fakeStore{}
	finalPayload := orchData("good-one", "p1", 100).DatabasePayload()
	snaps := &fakeSnapshots{finalizePayload: finalPayload, finalizeSnap: &models.PlanSnapshot{FetchedAt: orchNow()}}
	svc := orchService([]service.ProviderSource{good1, bad, good2}, st, snaps, &fakeLoader{}, &fakeEnricher{})

	res, err := svc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync err = %v, want nil on partial failure", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "bad-one") {
		t.Fatalf("SyncError = %v, want mention of bad-one", res.SyncError)
	}
	if len(st.savedIDs) != 2 || st.savedIDs[0] != "good-one" || st.savedIDs[1] != "good-two" {
		t.Fatalf("saved providers = %v, want [good-one good-two]", st.savedIDs)
	}
	if !st.savedAuth[1] {
		t.Fatalf("good-two save authoritative = false, want true")
	}
}

func TestSyncSkipsProviderOnCatalogCollapse(t *testing.T) {
	src := &fakeSource{id: "shrinking", data: orchData("shrinking", "p1", 100)}
	st := &fakeStore{count: 100}
	snaps := &fakeSnapshots{restoreErr: models.ErrNoSnapshot}
	svc := orchService([]service.ProviderSource{src}, st, snaps, &fakeLoader{}, &fakeEnricher{})

	res, err := svc.Sync(context.Background())
	// The only provider collapsed, so the run falls through to total-failure
	// handling; with no estimates and no snapshot the joined error surfaces.
	if err == nil || !strings.Contains(err.Error(), "keeping existing data") {
		t.Fatalf("expected collapse guard error, got err=%v result=%+v", err, res)
	}
	if len(st.savedIDs) != 0 {
		t.Fatalf("collapsing provider must not be saved, saved = %v", st.savedIDs)
	}
}

func TestSyncSkipsProviderWhenOnePlanCollapsesBehindSiblingGrowth(t *testing.T) {
	data := orchData("multi", "p1", 100)
	data.Plans = append(data.Plans, models.Plan{ID: "p2", ProviderID: "multi", Name: "p2"})
	data.PlanModels = make([]models.PlanModelEstimate, 0, 6)
	est := func(v float64) *float64 { return &v }
	for i := 0; i < 3; i++ {
		data.PlanModels = append(data.PlanModels,
			models.PlanModelEstimate{PlanID: "p1", ModelID: fmt.Sprintf("m%d", i), MonthlyCreditsUSD: 10, EstPerMonth: est(100)},
			models.PlanModelEstimate{PlanID: "p2", ModelID: fmt.Sprintf("m%d", i), MonthlyCreditsUSD: 10, EstPerMonth: est(100)},
		)
	}
	src := &fakeSource{id: "multi", data: data}
	good := &fakeSource{id: "good", data: orchData("good", "p3", 50)}
	st := &fakeStore{counts: map[string]int{"p1": 10, "p2": 2}}
	snaps := &fakeSnapshots{finalizePayload: orchData("good", "p3", 50).DatabasePayload(), finalizeSnap: &models.PlanSnapshot{FetchedAt: orchNow()}}
	svc := orchService([]service.ProviderSource{src, good}, st, snaps, &fakeLoader{}, &fakeEnricher{})

	res, err := svc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync err = %v, want nil with partial warning", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "keeping existing data") {
		t.Fatalf("SyncError = %v, want collapse guard warning", res.SyncError)
	}
	if len(st.savedIDs) != 1 || st.savedIDs[0] != "good" {
		t.Fatalf("only healthy provider should be saved, saved = %v", st.savedIDs)
	}
}

func TestSyncFinalizeFailureFallsBackToLoadedDB(t *testing.T) {
	src := &fakeSource{id: "good-one", data: orchData("good-one", "p1", 100)}
	st := &fakeStore{}
	snaps := &fakeSnapshots{finalizeErr: errors.New("snapshot write failed")}
	loaded := orchData("good-one", "p1", 100).DatabasePayload()
	loader := &fakeLoader{payload: loaded, snap: &models.PlanSnapshot{FetchedAt: orchNow()}}
	svc := orchService([]service.ProviderSource{src}, st, snaps, loader, &fakeEnricher{})

	res, err := svc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync err = %v, want nil with fallback warning", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "record snapshot") {
		t.Fatalf("SyncError = %v, want record snapshot mention", res.SyncError)
	}
	if len(res.Database.PlanModels) != 1 {
		t.Fatalf("expected loaded DB payload, got %+v", res.Database)
	}
}

func TestSyncTotalFailureRestoresSnapshot(t *testing.T) {
	bad := &fakeSource{id: "bad-one", err: errors.New("upstream down")}
	st := &fakeStore{}
	restored := orchData("good-one", "p1", 100).DatabasePayload()
	snaps := &fakeSnapshots{
		restorePayload: restored,
		restoreSnap:    &models.PlanSnapshot{FetchedAt: orchNow(), RolledBack: true},
	}
	svc := orchService([]service.ProviderSource{bad}, st, snaps, &fakeLoader{}, &fakeEnricher{})

	res, err := svc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync err = %v, want nil after restore", err)
	}
	if !res.RolledBack {
		t.Fatalf("expected RolledBack=true, got %+v", res)
	}
	if len(res.Database.PlanModels) != 1 {
		t.Fatalf("expected restored payload, got %+v", res.Database)
	}
}

func TestSyncTotalFailureWithoutSnapshotReturnsCrawlError(t *testing.T) {
	bad := &fakeSource{id: "bad-one", err: errors.New("upstream down")}
	snaps := &fakeSnapshots{restoreErr: models.ErrNoSnapshot}
	svc := orchService([]service.ProviderSource{bad}, &fakeStore{}, snaps, &fakeLoader{}, &fakeEnricher{})

	_, err := svc.Sync(context.Background())
	if err == nil || !strings.Contains(err.Error(), "bad-one") {
		t.Fatalf("err = %v, want joined crawl error mentioning bad-one", err)
	}
}

func TestSyncLockTimeoutReturnsCachedData(t *testing.T) {
	loaded := orchData("good-one", "p1", 100).DatabasePayload()
	loader := &fakeLoader{payload: loaded, snap: &models.PlanSnapshot{FetchedAt: orchNow()}}
	svc := service.New(service.Dependencies{
		Locker:    &mockLocker{err: fmt.Errorf("wrap: %w", service.ErrLockTimeout)},
		Clock:     func(context.Context) time.Time { return orchNow() },
		Store:     &fakeStore{},
		Snapshots: &fakeSnapshots{},
		Loader:    loader,
		Providers: []service.ProviderSource{&fakeSource{id: "good-one", data: orchData("good-one", "p1", 100)}},
	})

	res, err := svc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync err = %v, want nil on lock timeout", err)
	}
	if res.SyncError == nil || !strings.Contains(*res.SyncError, "sync already in progress") {
		t.Fatalf("SyncError = %v, want in-progress warning", res.SyncError)
	}
	if len(res.Database.PlanModels) != 1 {
		t.Fatalf("expected cached payload, got %+v", res.Database)
	}
}

func TestLoadPageDataAutoSyncsOnlyWhenEmpty(t *testing.T) {
	src := &fakeSource{id: "good-one", data: orchData("good-one", "p1", 100)}
	loader := &fakeLoader{hasEst: map[string]bool{"oc-go": true}}
	svc := orchService([]service.ProviderSource{src}, &fakeStore{}, &fakeSnapshots{}, loader, &fakeEnricher{})

	if _, err := svc.LoadPageData(context.Background(), true); err != nil {
		t.Fatalf("LoadPageData err = %v", err)
	}
	if src.calls != 0 {
		t.Fatalf("source Build called %d times with populated DB, want 0", src.calls)
	}

	loader.hasEst = map[string]bool{}
	snaps := &fakeSnapshots{finalizePayload: orchData("good-one", "p1", 100).DatabasePayload(), finalizeSnap: &models.PlanSnapshot{FetchedAt: orchNow()}}
	svc2 := orchService([]service.ProviderSource{src}, &fakeStore{}, snaps, loader, &fakeEnricher{})
	if _, err := svc2.LoadPageData(context.Background(), true); err != nil {
		t.Fatalf("LoadPageData empty err = %v", err)
	}
	if src.calls != 1 {
		t.Fatalf("source Build calls = %d after empty load, want 1", src.calls)
	}
}

func TestProviderSourcesContract(t *testing.T) {
	sources := []struct {
		src      service.ProviderSource
		wantID   string
		wantAuth bool
	}{
		{src: crawlopencode.New(testutil.FakeFetcher{}), wantID: "opencode", wantAuth: true},
		{src: crawlcommandcode.New(testutil.FakeFetcher{}), wantID: "command-code", wantAuth: false},
		{src: crawlopenkodo.New(testutil.FakeFetcher{}), wantID: "openkodo", wantAuth: false},
		{src: crawltokenharbor.New(testutil.FakeFetcher{}), wantID: "tokenharbor", wantAuth: false},
		{src: crawlvercel.New(testutil.FakeFetcher{}), wantID: "vercel", wantAuth: false},
		{src: crawlopendesign.New(testutil.FakeFetcher{}), wantID: "opendesign", wantAuth: false},
		{src: crawlrouterplus.New(testutil.FakeFetcher{}), wantID: "routerplus", wantAuth: false},
	}
	for _, tc := range sources {
		if tc.src.ID() != tc.wantID {
			t.Fatalf("source ID = %q, want %q", tc.src.ID(), tc.wantID)
		}
		if tc.src.Authoritative() != tc.wantAuth {
			t.Fatalf("%s Authoritative = %v, want %v", tc.wantID, tc.src.Authoritative(), tc.wantAuth)
		}
		if _, err := tc.src.Build(context.Background(), orchNow()); !errors.Is(err, crawl.ErrEmptyCrawlResult) {
			t.Fatalf("%s Build on empty upstream err = %v, want ErrEmptyCrawlResult", tc.wantID, err)
		}
	}
}
