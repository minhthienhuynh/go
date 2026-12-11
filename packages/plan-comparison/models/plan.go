package models

import "time"

// Plan represents a provider subscription plan and its credit/usage caps persisted in the plan_comparison_plans table.
type Plan struct {
	ID                  string     `json:"id"`
	ProviderID          string     `json:"provider_id"`
	Name                string     `json:"name"`
	MonthlyPriceUSD     float64    `json:"monthly_price_usd"`
	MonthlyCreditUSD    float64    `json:"monthly_credit_usd"`
	HasAPIAccess        bool       `json:"has_api_access"`
	Limit5hUSD          *float64   `json:"limit_5h_usd,omitempty" db:"limit_5h_usd"`
	LimitWeeklyUSD      *float64   `json:"limit_weekly_usd,omitempty"`
	LimitMonthlyUSD     float64    `json:"limit_monthly_usd"`
	Limit5hPercent      *float64   `json:"limit_5h_percent,omitempty" db:"limit_5h_percent"`
	LimitWeeklyPercent  *float64   `json:"limit_weekly_percent,omitempty"`
	LimitMonthlyPercent *float64   `json:"limit_monthly_percent,omitempty"`
	CreatedAt           *time.Time `json:"-"`
	UpdatedAt           *time.Time `json:"-"`

	Provider  *Provider           `json:"provider,omitzero" model:"belongs_to"`
	Estimates []PlanModelEstimate `json:"estimates,omitzero" model:"has_many"`
}

// TableName maps Plan to the plan_comparison_plans table.
func (Plan) TableName() string {
	return "plan_comparison_plans"
}

// DefaultProvider returns the canonical OpenCode Go provider row.
func DefaultProvider() Provider {
	return Provider{
		ID:   "opencode",
		Name: "OpenCode Go",
	}
}

// DefaultCommandCodeProvider returns the canonical Command Code provider row.
func DefaultCommandCodeProvider() Provider {
	return Provider{
		ID:   "command-code",
		Name: "Command Code",
	}
}

// DefaultOpenKodoProvider returns the canonical OpenKodo provider row.
func DefaultOpenKodoProvider() Provider {
	return Provider{
		ID:   "openkodo",
		Name: "OpenKodo",
	}
}

// DefaultProviders returns all default providers tracked by the package.
func DefaultProviders() []Provider {
	return []Provider{
		DefaultProvider(),
		DefaultCommandCodeProvider(),
		DefaultOpenKodoProvider(),
	}
}

// DefaultPlan returns the canonical OpenCode Go subscription plan row.
func DefaultPlan() Plan {
	return newOpenCodePlan("oc-go", "OpenCode Go", 10, 60)
}

// DefaultGoPlusPlan returns the canonical OpenCode Go Plus subscription plan row.
func DefaultGoPlusPlan() Plan {
	return newOpenCodePlan("oc-go-plus", "OpenCode Go Plus", 40, 240)
}

// DefaultCommandCodeGoPlan returns the canonical Command Code Go Plan row.
func DefaultCommandCodeGoPlan() Plan {
	limit5h := 3.0
	limitWeekly := 6.0
	p5h := 30.0
	pWeekly := 60.0
	pMonthly := 100.0

	return Plan{
		ID:                  "cmd-go",
		ProviderID:          "command-code",
		Name:                "Go Plan",
		MonthlyPriceUSD:     1,
		MonthlyCreditUSD:    10,
		HasAPIAccess:        false,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     10,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultOpenKodoLitePlan returns the canonical OpenKodo Lite subscription plan row.
func DefaultOpenKodoLitePlan() Plan {
	limit5h := 10.0
	limitWeekly := 20.0
	p5h := 25.0
	pWeekly := 50.0
	pMonthly := 100.0

	return Plan{
		ID:                  "ok-lite",
		ProviderID:          "openkodo",
		Name:                "Lite",
		MonthlyPriceUSD:     4.99,
		MonthlyCreditUSD:    40,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     40,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultPlans returns all subscription plans tracked by the package.
func DefaultPlans() []Plan {
	return []Plan{
		DefaultPlan(),
		DefaultGoPlusPlan(),
		DefaultCommandCodeGoPlan(),
		DefaultOpenKodoLitePlan(),
	}
}

func newOpenCodePlan(id, name string, monthlyPriceUSD, monthlyCreditUSD float64) Plan {
	limit5h := monthlyCreditUSD * 0.20
	limitWeekly := monthlyCreditUSD * 0.50
	pct5h := 20.0
	pctWeekly := 50.0
	pctMonthly := 100.0
	return Plan{
		ID:                  id,
		ProviderID:          "opencode",
		Name:                name,
		MonthlyPriceUSD:     monthlyPriceUSD,
		MonthlyCreditUSD:    monthlyCreditUSD,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     monthlyCreditUSD,
		Limit5hPercent:      &pct5h,
		LimitWeeklyPercent:  &pctWeekly,
		LimitMonthlyPercent: &pctMonthly,
	}
}
