package migrations

import "go.laravel.com/db"

// All lists every database migration shipped by the plan-comparison package in order.
var All = []db.Migration{
	{Name: "2026_12_04_000001_create_providers_table", Run: createProvidersTable},
	{Name: "2026_12_04_000002_create_plans_table", Run: createPlansTable},
	{Name: "2026_12_04_000003_create_models_table", Run: createModelsTable},
	{Name: "2026_12_04_000004_create_model_pricing_table", Run: createModelPricingTable},
	{Name: "2026_12_04_000005_create_plan_model_estimates_table", Run: createPlanModelEstimatesTable},
	{Name: "2026_12_04_000006_create_plan_snapshots_table", Run: createPlanSnapshotsTable},
	{Name: "2026_12_11_000007_add_boost_columns_to_plan_model_estimates", Run: addBoostColumnsToPlanModelEstimates},
	{Name: "2026_12_27_000008_drop_openkodo_go_plan", Run: dropOpenKodoGoPlan},
}
