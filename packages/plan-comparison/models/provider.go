package models

import "time"

// Provider represents an AI subscription plan provider persisted in the plan_comparison_providers table.
type Provider struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"-"`
	UpdatedAt *time.Time `json:"-"`

	Plans         []Plan         `json:"plans,omitzero" model:"has_many"`
	ModelPricings []ModelPricing `json:"model_pricings,omitzero" model:"has_many"`
}

// TableName maps Provider to the plan_comparison_providers table.
func (Provider) TableName() string {
	return "plan_comparison_providers"
}
