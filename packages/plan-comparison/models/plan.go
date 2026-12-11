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
