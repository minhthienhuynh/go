package models

import "time"

// PricingTier distinguishes standard from peak/off-peak per-token pricing rows.
type PricingTier string

const (
	TierStandard PricingTier = "standard"
	TierPeak     PricingTier = "peak"
	TierOffPeak  PricingTier = "off_peak"
)

// ModelPricing represents per-million-token pricing for a model tier persisted in model_pricing.
type ModelPricing struct {
	ID           int64       `json:"-"`
	ProviderID   string      `json:"provider_id"`
	ModelID      string      `json:"model_id"`
	Tier         PricingTier `json:"tier"`
	PeakSchedule *string     `json:"peak_schedule,omitempty"`
	Input        float64     `json:"input"`
	Output       float64     `json:"output"`
	CacheRead    float64     `json:"cache_read"`
	CacheWrite   *float64    `json:"cache_write,omitempty"`
	CreatedAt    *time.Time  `json:"-"`
	UpdatedAt    *time.Time  `json:"-"`

	Provider *Provider `json:"provider,omitzero" model:"belongs_to"`
	Model    *AIModel  `json:"model,omitzero" model:"belongs_to,foreign_key=model_id"`
}

// TableName maps ModelPricing to the normalized plan_comparison_model_pricing table.
func (ModelPricing) TableName() string {
	return "plan_comparison_model_pricing"
}
