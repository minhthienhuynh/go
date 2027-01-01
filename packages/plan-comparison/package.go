package plancomparison

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"plancomparison/crawl"
	crawlcommandcode "plancomparison/crawl/commandcode"
	crawlopencode "plancomparison/crawl/opencode"
	crawlopendesign "plancomparison/crawl/opendesign"
	crawlopenkodo "plancomparison/crawl/openkodo"
	crawlrouterplus "plancomparison/crawl/routerplus"
	crawltokenharbor "plancomparison/crawl/tokenharbor"
	crawlvercel "plancomparison/crawl/vercel"
	"plancomparison/migrations"
	"plancomparison/models"
	"plancomparison/seeders"
	"plancomparison/service"
	"plancomparison/store"
)

const syncLockWait = 10 * time.Second

// Config configures the plan-comparison Laravel for Go package.
type Config struct {
	BasePath        string
	RefreshThrottle time.Duration
	EnableSchedule  bool
	AutoSyncOnEmpty bool
}

// Package integrates plan-comparison routes, migrations, seeders, and commands.
// The Inertia page component and frontend assets live in the host application
// (see "Host Integration" in the README); the package registers no views or
// assets of its own.
type Package struct {
	configure []func(*Config)
	cfg       Config
	svc       pageService
}

// New constructs a Package with optional programmatic configuration overrides.
func New(configure ...func(*Config)) *Package {
	return &Package{
		configure: configure,
	}
}

// From returns the registered *Package instance from ctx.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Config returns the resolved configuration for this registered package instance.
func (p *Package) Config() Config {
	return p.cfg
}

// Register installs the package's services, migrations, seeders, routes, and commands.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		BasePath:        env.String("PLAN_COMPARISON_PATH", "/plan-comparison"),
		RefreshThrottle: env.Value("PLAN_COMPARISON_REFRESH_THROTTLE", time.Minute, parsePositiveDuration),
		EnableSchedule:  env.Bool("PLAN_COMPARISON_SCHEDULE", true),
		AutoSyncOnEmpty: env.Bool("PLAN_COMPARISON_AUTO_SYNC", true),
	}

	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	cfg.BasePath = normalizeBasePath(cfg.BasePath)
	if cfg.RefreshThrottle < time.Millisecond {
		return fmt.Errorf("plancomparison: RefreshThrottle must be at least 1ms, got %s", cfg.RefreshThrottle)
	}

	// Bind per-application state onto an isolated copy so reusing one *Package
	// across multiple Register calls or parallel apps never bleeds or races.
	bound := &Package{
		configure: slices.Clone(p.configure),
		cfg:       cfg,
		svc:       newSyncService(),
	}

	app.Services(bound)
	app.Migrations(migrations.All...)
	app.Seeders(seeders.All...)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get(bound.cfg.BasePath, bound.show).Name("plancomparison.index")
		route.Post(bound.refreshPath(), bound.refresh).
			Name("plancomparison.refresh").
			Middleware(middleware.ThrottlePer(1, bound.cfg.RefreshThrottle).WithBucket("plancomparison-refresh").Globally())
	})

	app.Commands(&SyncCommand{pkg: bound})
	if bound.cfg.EnableSchedule {
		registerSchedule(app, bound)
	}

	return nil
}

func (p *Package) refreshPath() string {
	base := strings.TrimRight(p.cfg.BasePath, "/")
	return base + "/refresh"
}

func (p *Package) serviceFor() pageService {
	if p.svc != nil {
		return p.svc
	}
	return newSyncService()
}

// Sync runs a full provider sync through the package service (for jobs and host handlers).
func (p *Package) Sync(ctx context.Context) (models.SyncResult, error) {
	return p.serviceFor().Sync(ctx)
}

// LoadPageData loads the persisted dataset, auto-syncing when empty if requested.
func (p *Package) LoadPageData(ctx context.Context, autoSyncOnEmpty bool) (models.SyncResult, error) {
	return p.serviceFor().LoadPageData(ctx, autoSyncOnEmpty)
}

func newSyncService() *service.Service {
	st := store.Store{}
	fetcher := crawl.FrameworkFetcher{}
	return service.New(service.Dependencies{
		Locker:    laravelLocker{},
		Clock:     date.Now,
		Store:     st,
		Snapshots: st,
		Loader:    st,
		Providers: []service.ProviderSource{
			crawlopencode.New(fetcher),
			crawlcommandcode.New(fetcher),
			crawlopenkodo.New(fetcher),
			crawltokenharbor.New(fetcher),
			crawlvercel.New(fetcher),
			crawlopendesign.New(fetcher),
			crawlrouterplus.New(fetcher),
		},
		NewEnricher: func(ctx context.Context) service.Enricher {
			return crawl.NewEnricher(ctx, fetcher)
		},
	})
}

func parsePositiveDuration(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, errors.New("isn't a valid duration")
	}
	if d < time.Millisecond {
		return 0, errors.New("must be at least 1ms")
	}
	return d, nil
}

func normalizeBasePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "/plan-comparison"
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

type laravelLocker struct{}

func (laravelLocker) WithLock(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) error) error {
	err := cache.Lock(key, ttl).BlockRun(ctx, syncLockWait, fn)
	var lockTimeout *cache.LockTimeoutError
	if errors.As(err, &lockTimeout) {
		return fmt.Errorf("%w: %w", service.ErrLockTimeout, err)
	}
	return err
}
