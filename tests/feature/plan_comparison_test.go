package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestThePlanComparisonPageRenders(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"PLAN_COMPARISON_AUTO_SYNC": "false",
	}))

	client.Get("/plan-comparison").
		AssertOK().
		AssertInertia("PlanComparison/Index").
		AssertProp("refreshUrl", "/plan-comparison/refresh")
}
