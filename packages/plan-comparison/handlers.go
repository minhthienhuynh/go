package plancomparison

import (
	"context"
	"net/http"
	"sort"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"plancomparison/crawl/modelmap"
	"plancomparison/models"
)

// pageService is the narrow service surface the HTTP handlers and CLI consume.
type pageService interface {
	LoadPageData(ctx context.Context, autoSyncOnEmpty bool) (models.SyncResult, error)
	Sync(ctx context.Context) (models.SyncResult, error)
}

// PageProps is the Inertia page payload for PlanComparison/Index. The page
// component lives in the host application
// (resources/js/pages/PlanComparison/Index.tsx); these fields are the data
// contract it receives:
//
//   - Database: the full comparison dataset (providers, plans, models,
//     pricing, plan estimates)
//   - FetchedAt: ISO timestamp of the last successful sync
//   - RolledBack: true when the payload was restored from a snapshot after a
//     failed sync
//   - SyncError: warning from the last sync, when any
//   - RefreshURL: endpoint the page POSTs to for an on-demand refresh
//   - CSRFToken: session token for that POST, empty without a session
type PageProps struct {
	Database    models.DatabasePayload `json:"database"`
	FetchedAt   string                 `json:"fetchedAt"`
	RolledBack  bool                   `json:"rolledBack"`
	SyncError   *string                `json:"syncError,omitempty"`
	MappingGaps []models.ModelMapGap   `json:"mappingGaps,omitempty"`
	ModelMap    []models.ModelMapEntry `json:"modelMap,omitempty"`
	RefreshURL  string                 `json:"refreshUrl"`
	CSRFToken   string                 `json:"csrfToken,omitempty"`
}

// Component returns the Inertia page component name.
func (PageProps) Component() string { return "PlanComparison/Index" }

func (p *Package) show(r *web.Request) *web.Response {
	res := prepareResult(p.serviceFor().LoadPageData(r, p.cfg.AutoSyncOnEmpty))

	csrfToken := ""
	if r.HasSession() {
		csrfToken = r.Session().Token()
	}

	return inertia.RenderPage(PageProps{
		Database:    res.Database,
		FetchedAt:   res.FetchedAt,
		RolledBack:  res.RolledBack,
		SyncError:   res.SyncError,
		MappingGaps: res.MappingGaps,
		ModelMap:    modelMapEntries(),
		RefreshURL:  p.refreshPath(),
		CSRFToken:   csrfToken,
	})
}

func modelMapEntries() []models.ModelMapEntry {
	canonicals := make([]string, 0, len(modelmap.Aliases))
	for canonical := range modelmap.Aliases {
		canonicals = append(canonicals, canonical)
	}
	sort.Strings(canonicals)
	entries := make([]models.ModelMapEntry, 0, len(canonicals))
	for _, canonical := range canonicals {
		byProvider := modelmap.Aliases[canonical]
		providers := make([]string, 0, len(byProvider))
		for provider := range byProvider {
			providers = append(providers, provider)
		}
		sort.Strings(providers)
		rawIDs := make([]models.ModelMapProviderID, 0, len(providers))
		for _, provider := range providers {
			rawIDs = append(rawIDs, models.ModelMapProviderID{Provider: provider, RawID: byProvider[provider]})
		}
		entries = append(entries, models.ModelMapEntry{CanonicalID: canonical, RawIDs: rawIDs})
	}
	return entries
}

func (p *Package) refresh(r *web.Request) *web.Response {
	rawRes, err := p.serviceFor().Sync(r)
	res := prepareResult(rawRes, err)
	if err == nil {
		return web.JSON(res)
	}

	if len(res.Database.PlanModels) > 0 || len(res.Database.Models) > 0 {
		return web.JSON(res)
	}

	return web.JSON(res).WithStatus(http.StatusBadGateway)
}

func setSyncError(res *models.SyncResult, err error) {
	if err != nil && res.SyncError == nil {
		msg := err.Error()
		res.SyncError = &msg
	}
}

// prepareResult applies the sync error (when not already set by the service)
// and normalizes the payload for rendering.
func prepareResult(res models.SyncResult, err error) models.SyncResult {
	setSyncError(&res, err)
	res.Database = res.Database.Normalized()
	return res
}
