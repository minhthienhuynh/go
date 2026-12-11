package models

import "time"

// PlanModelEstimate stores per-model monthly credit and request estimates in plan_model_estimates.
type PlanModelEstimate struct {
	ID                int64      `json:"-"`
	PlanID            string     `json:"plan_id"`
	ModelID           string     `json:"model_id"`
	MonthlyCreditsUSD float64    `json:"monthly_credits_usd"`
	EstPer5h          *float64   `json:"est_per_5h,omitempty" db:"est_per_5h"`
	EstPerWeek        *float64   `json:"est_per_week,omitempty"`
	EstPerMonth       *float64   `json:"est_per_month,omitempty"`
	BoostMultiple     *float64   `json:"boost_multiple,omitempty"`
	BaseEstPerMonth   *float64   `json:"base_est_per_month,omitempty"`
	SourceURL         *string    `json:"source_url,omitempty"`
	FetchedAt         *time.Time `json:"fetched_at,omitempty"`
	CreatedAt         *time.Time `json:"-"`
	UpdatedAt         *time.Time `json:"-"`

	Plan  *Plan    `json:"plan,omitzero" model:"belongs_to"`
	Model *AIModel `json:"model,omitzero" model:"belongs_to,foreign_key=model_id"`
}

// TableName maps PlanModelEstimate to the normalized plan_comparison_plan_model_estimates table.
func (PlanModelEstimate) TableName() string {
	return "plan_comparison_plan_model_estimates"
}
