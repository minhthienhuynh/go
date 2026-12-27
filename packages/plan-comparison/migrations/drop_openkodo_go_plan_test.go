package migrations

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

func TestDropOpenKodoGoPlanRemovesPlanAndEstimatesOnly(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: All,
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite::memory:",
		"OTEL_SDK_DISABLED": "true",
		"CACHE_STORE":       "memory",
		"SESSION_DRIVER":    "memory",
	}), laraveltest.RefreshDatabase)

	ctx := client.Context()
	conn := db.From(ctx)

	if got := All[len(All)-1].Name; got != "2026_12_27_000008_drop_openkodo_go_plan" {
		t.Fatalf("last migration name = %q, want 2026_12_27_000008_drop_openkodo_go_plan", got)
	}

	statements := []string{
		`INSERT INTO plan_comparison_providers (id, name, created_at, updated_at) VALUES ('openkodo', 'OpenKodo', '2026-12-27 00:00:00', '2026-12-27 00:00:00')`,
		`INSERT INTO plan_comparison_plans (id, provider_id, name, monthly_price_usd, monthly_credit_usd, has_api_access, limit_monthly_usd, created_at, updated_at) VALUES ('ok-go', 'openkodo', 'Go', 9.9, 120, 1, 120, '2026-12-27 00:00:00', '2026-12-27 00:00:00')`,
		`INSERT INTO plan_comparison_plans (id, provider_id, name, monthly_price_usd, monthly_credit_usd, has_api_access, limit_monthly_usd, created_at, updated_at) VALUES ('ok-lite', 'openkodo', 'Lite', 4.99, 40, 1, 40, '2026-12-27 00:00:00', '2026-12-27 00:00:00')`,
		`INSERT INTO plan_comparison_models (id, name, supports_text, supports_vision, supports_reasoning, created_at, updated_at) VALUES ('m-ok', 'M OK', 1, 0, 0, '2026-12-27 00:00:00', '2026-12-27 00:00:00')`,
		`INSERT INTO plan_comparison_plan_model_estimates (plan_id, model_id, monthly_credits_usd, fetched_at) VALUES ('ok-go', 'm-ok', 20, '2026-12-27 00:00:00')`,
		`INSERT INTO plan_comparison_plan_model_estimates (plan_id, model_id, monthly_credits_usd, fetched_at) VALUES ('ok-lite', 'm-ok', 10, '2026-12-27 00:00:00')`,
	}
	for _, q := range statements {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("seed query failed: %v\n%s", err, q)
		}
	}

	if err := dropOpenKodoGoPlan(ctx); err != nil {
		t.Fatalf("dropOpenKodoGoPlan: %v", err)
	}

	assertCount := func(query string, want int) {
		t.Helper()
		var got int
		if err := conn.QueryRowContext(ctx, query).Scan(&got); err != nil {
			t.Fatalf("query failed: %v", err)
		}
		if got != want {
			t.Fatalf("%s = %d, want %d", query, got, want)
		}
	}
	assertCount(`SELECT COUNT(*) FROM plan_comparison_plans WHERE id = 'ok-go'`, 0)
	assertCount(`SELECT COUNT(*) FROM plan_comparison_plans WHERE id = 'ok-lite'`, 1)
	assertCount(`SELECT COUNT(*) FROM plan_comparison_plan_model_estimates WHERE plan_id = 'ok-go'`, 0)
	assertCount(`SELECT COUNT(*) FROM plan_comparison_plan_model_estimates WHERE plan_id = 'ok-lite'`, 1)
	assertCount(`SELECT COUNT(*) FROM plan_comparison_providers WHERE id = 'openkodo'`, 1)
	assertCount(`SELECT COUNT(*) FROM plan_comparison_models WHERE id = 'm-ok'`, 1)

	if err := dropOpenKodoGoPlan(ctx); err != nil {
		t.Fatalf("second dropOpenKodoGoPlan should be a no-op, got %v", err)
	}
}
