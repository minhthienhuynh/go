package plancomparison

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"plancomparison/models"
)

// PageProps is the Inertia page payload for PlanComparison/Index.
type PageProps struct {
	Database   models.DatabasePayload `json:"database"`
	FetchedAt  string                 `json:"fetchedAt"`
	RolledBack bool                   `json:"rolledBack"`
	SyncError  *string                `json:"syncError,omitempty"`
	RefreshURL string                 `json:"refreshUrl"`
	CSRFToken  string                 `json:"csrfToken,omitempty"`
}

// Component returns the Inertia page component name.
func (PageProps) Component() string { return "PlanComparison/Index" }

func (p *Package) show(r *web.Request) *web.Response {
	res, err := p.serviceFor().LoadPageData(r, p.cfg.AutoSyncOnEmpty)
	setSyncError(&res, err)
	res.Database = res.Database.Normalized()

	csrfToken := ""
	if r.HasSession() {
		csrfToken = r.Session().Token()
	}

	return inertia.RenderPage(PageProps{
		Database:   res.Database,
		FetchedAt:  res.FetchedAt,
		RolledBack: res.RolledBack,
		SyncError:  res.SyncError,
		RefreshURL: p.refreshPath(),
		CSRFToken:  csrfToken,
	})
}

func (p *Package) refresh(r *web.Request) *web.Response {
	res, err := p.serviceFor().Sync(r)
	res.Database = res.Database.Normalized()
	if err == nil {
		return web.JSON(res)
	}

	setSyncError(&res, err)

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
