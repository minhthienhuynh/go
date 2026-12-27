# `plancomparison` — Independent Plan Comparison Package

`plancomparison` is a [Laravel for Go](https://go.laravel.com) package (`packages/plan-comparison`) that compares OpenCode Go, Command Code Go/GOAT, OpenDesign Go, OpenKodo Lite, Token Harbor Agent Pass, RouterPlus Pass, and Vercel Token Pass subscription plans against model API pricing, token estimates, and intelligence benchmarks via an Inertia v3 + React + TypeScript + TanStack Charts UI (`resources/js/pages/PlanComparison/Index.tsx`).

## Features

- **Framework-free core:** `crawl/` and `store/` separate upstream scraping/enrichment and persistence cleanly.
- **Upstream sync & enrichment:** Syncs each provider independently and sequentially — OpenCode Go model/pricing data and computed request estimates come from `https://opencode.ai/inference/go/v1/models`, Command Code Go (`https://commandcode.ai/docs/plans/go`) and GOAT (`https://commandcode.ai/docs/plans/goat`, best-effort: failures degrade to a Go-only payload), OpenKodo's public JSON APIs (`https://openkodo.ai/api/public/models`, `/api/public/plans`) serve Lite plan price/window limits, allowances, and published `model_requests` (`five_hour`, `monthly`) estimates (`ok-lite`; no weekly request estimate; token pricing taken from the Lite allowance models), Token Harbor (`https://tokenharbor.ai/pricing`, `https://tokenharbor.ai/models`), Vercel Token Pass (`https://vercel.com/docs/ai-gateway/token-pass.md` list prices + per-model usage scoped to the 7 canonical models stated on `https://vercel.com/get/token-pass#token-pass-plans`, excluding doc-only DeepSeek alias/1017 IDs; no native request estimates), RouterPlus Pass (`https://app.routerplus.com/docs/pricing.md` `## RouterPlus Pass` section: `$5/month` with `$125` monthly allowance and DeepSeek V4.1 Flash 1214 list pricing at peak rates 24/7; no native request estimates; fail-closed), and OpenDesign Go (`https://open-design.ai/pricing/` usage table for Go monthly usage caps and native request estimates + `https://router.open-design.ai/models/` Router model metadata and list token pricing; Kimi K3.2 Flash Eco inherits Kimi K3.2 Flash metadata/pricing when Router omits it; HTML only, fail-closed) — enriching with Artificial Analysis and `models.dev`. A provider whose estimate count collapses versus the database (a degraded upstream parse) is rejected so the stored catalog is preserved.
- **Portable schema & snapshot safety:** Ships 8 SQLite/PostgreSQL-compatible migrations (6 create-table migrations — `providers`, `plans`, `models`, `model_pricing`, `plan_model_estimates`, `plan_snapshots` — one `Alter` adding nullable boost columns to `plan_model_estimates`, and one data migration `2026_12_27_000008_drop_openkodo_go_plan` removing the retired `ok-go` plan and its estimates), idempotent seeders (`plancomparison:plans`), and 3-snapshot retention (restore strips retired `ok-go` data). The latest snapshot is restored only when a sync fails entirely *and* the database holds no estimates yet; partial failures keep the other provider's data. **The `models` table has a `slug` column** (non-null, default `""`) holding the hyphenated form of each model's canonical ID for cross-provider matching — databases created before it was added must be rebuilt destructively with `migrate:fresh` before serving (the package is pre-merge; deployment uses `migrate:fresh` + full resync).
- **Scheduled & CLI sync:** Registers `plancomparison:sync` and a daily schedule (`Daily()`), plus `GET /plan-comparison` (Inertia `PlanComparison/Index`) and throttled `POST /plan-comparison/refresh`.

## Host Integration

Requires `go.laravel.com v0.7.0` or newer (`go 1.27`). On v0.6.0+ the host's proxy middleware setting is `m.TrustedProxies` (formerly `m.Proxies`).

Add the local module replacement in the host `go.mod`:

```go
require plancomparison v0.0.0

replace plancomparison => ./packages/plan-comparison
```

Register `postgres.Driver` and `plancomparison.New()` in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"plancomparison"
)

func Options() laravel.Options {
	return laravel.Options{
		Drivers:  []db.Driver{postgres.Driver},
		Packages: []laravel.Package{plancomparison.New()},
		// ...
	}
}
```

The package registers no views or assets of its own: it renders an Inertia
page (`PlanComparison/Index`), and the framework has no embedded-page
mechanism for packages, so the host application must provide the frontend.
Before serving the page, set up all of the following (this repository's own
host wiring is the reference):

1. **Inertia middleware** in the web group (`inertia.Middleware{}` appended in
   `bootstrap/app.go`), as a new Inertia application provides.
2. **A root view** at `resources/views/app.html` (registered via the host's
   `Views` option) that loads the host JS entry and resolves page components
   under `resources/js/pages/<Component>.tsx` — for this package,
   `PlanComparison/Index`. This repository's `resources/views/app.html` shows
   the pattern (`viteReactRefresh`, `vite` with the component path, `.Head`,
   `.Body`).
3. **The page component and frontend sources**: copy
   `resources/js/pages/PlanComparison/Index.tsx` and
   `resources/js/plan-comparison/**` from this repository into the host, or
   implement your own component against the `PageProps` contract in
   `handlers.go` (the payload shapes are `models.DatabasePayload` and
   friends). Then run `npm install && npm run build` in the host.
4. **Verify in the host**, not just in the package: the package tests inject
   a fake root view, so they pass even if the host page is missing. Load the
   route in the host (feature test or browser) to confirm the component
   resolves.

## API & Structure

**Layout** (dependencies point inward; `package.go` is the composition root):

| Path | Holds |
| --- | --- |
| `package.go` | `Package`/`Config`/`New`/`From`/`Register` — wires adapters, routes, throttle, schedule |
| `handlers.go` / `commands.go` | Thin HTTP (`show`/`refresh`) and CLI (`plancomparison:sync`) over the `pageService` port |
| `crawl/` | Provider adapters behind a `Fetcher` port (`opencode/`, `commandcode/`, `openkodo/`, `tokenharbor/`, `vercel/`, `opendesign/`, `routerplus/` subpackages) plus enrichment (AA + models.dev) |
| `service/` | Application core: consumer-defined ports (`ProviderSource`, `PayloadStore`, `SnapshotManager`, `DatabaseLoader`, `Enricher`, `Locker`) and sync/load orchestration |
| `store/` | Persistence adapter (stateless `Store`): provider-payload resolution/merge, loading, snapshots, seeding; owns its transactions |
| `models/` | Row types (one file per type, prefixed `TableName()`s), reference-data seeds, identity normalization, sync payload types |
| `migrations/` / `seeders/` | Shipped migrations (`migrations.All`) and the `plancomparison:plans` seeder |

**Public API:** `New(configure...)`, `From(ctx)`, `Config()`, `Register()`, plus the delegating service accessors below. Jobs and host handlers reach the service through the registered package value, per the Laravel package guide:

```go
func (SyncJob) Handle(ctx context.Context) error {
	_, err := plancomparison.From(ctx).Sync(ctx)
	return err
}
```

`Sync(ctx)` runs a full locked provider sync (same path as the refresh endpoint; lock contention returns cached data with a warning). `LoadPageData(ctx, autoSyncOnEmpty)` loads the persisted dataset, syncing once when empty if requested. Note a request-scoped `Sync` call performs the full crawl — prefer a queued job for scheduled work.

**Module path:** this package is a *local* module (`module plancomparison` + host `replace => ./packages/plan-comparison`) because it is a fork-app feature, not a published library. Revisit (public module path, versioning, embedded frontend assets per the package guide) only if upstream publication is actually decided.

## Configuration

### Database (`.env`)

Configure PostgreSQL in the host `.env` before running migrations or serving requests:

```dotenv
DATABASE_URL=postgres://postgres@127.0.0.1:5432/laravel
```

### Optional `PLAN_COMPARISON_*` Overrides

| Environment Variable | Default | Description |
| --- | --- | --- |
| `PLAN_COMPARISON_PATH` | `/plan-comparison` | Base web path (`POST <base>/refresh` is derived from it). |
| `PLAN_COMPARISON_REFRESH_THROTTLE` | `1m` | Minimum duration (`>= 1ms`) between `POST` refresh requests, enforced globally across all clients. |
| `PLAN_COMPARISON_SCHEDULE` | `true` | Enables daily scheduled execution of `plancomparison:sync`. |
| `PLAN_COMPARISON_AUTO_SYNC` | `true` | Automatically triggers an initial sync when `GET` loads with no estimates for any default plan in the DB. |

Programmatic overrides are also supported via `plancomparison.New(func(cfg *plancomparison.Config) { ... })`.

## CLI & Routes

Run migrations and sync manually from the host application root:

```bash
go run . migrate
go run . plancomparison:sync
go run . route:list
```

Registered web routes (using default `PLAN_COMPARISON_PATH`):
- `GET /plan-comparison` (`plancomparison.index`) — Renders the comparison page with hydrated JSON props.
- `POST /plan-comparison/refresh` (`plancomparison.refresh`) — Triggers a throttled sync and returns JSON results.

## Testing & Frontend Development

### Go Tests (SQLite Default or PostgreSQL)

Package integration tests default to `sqlite::memory:` when `DATABASE_URL` is unset, and automatically run against PostgreSQL when `DATABASE_URL` is provided:

```bash
cd packages/plan-comparison
go vet ./...
go test -race ./...

# Optional: run package integration tests against PostgreSQL
DATABASE_URL=postgres://postgres@127.0.0.1:5432/laravel go test -race ./...
```

### Frontend Tests, Typecheck & Build

Run from the host application root:

```bash
npm test
npm run types:check
npm run check
npm run build
```
