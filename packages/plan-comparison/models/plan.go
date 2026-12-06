package models

import "time"

// Plan represents a provider subscription plan and its credit/usage caps persisted in the plans table.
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
	WeeklyWindowDays    *int       `json:"weekly_window_days,omitempty"`
	CreatedAt           *time.Time `json:"-"`
	UpdatedAt           *time.Time `json:"-"`

	Provider  *Provider           `json:"provider,omitzero" model:"belongs_to"`
	Estimates []PlanModelEstimate `json:"estimates,omitzero" model:"has_many"`
}

// DefaultProvider returns the canonical OpenCode Go provider row.
func DefaultProvider() Provider {
	return Provider{
		ID:   "opencode",
		Name: "OpenCode Go",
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

// DefaultPlans returns all OpenCode subscription plans tracked by the package.
func DefaultPlans() []Plan {
	return []Plan{
		DefaultPlan(),
		DefaultGoPlusPlan(),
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
