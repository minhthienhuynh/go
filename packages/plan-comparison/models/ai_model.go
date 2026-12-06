package models

import "time"

// AIModel represents metadata and capabilities for an AI model persisted in the models table.
type AIModel struct {
	ID                string     `json:"id"`
	Slug              string     `json:"slug"`
	Name              string     `json:"name"`
	Vendor            *string    `json:"vendor,omitempty"`
	Family            *string    `json:"family,omitempty"`
	ContextWindow     *int64     `json:"context_window,omitempty"`
	OutputLimit       *int64     `json:"output_limit,omitempty"`
	SupportsText      bool       `json:"supports_text"`
	SupportsVision    bool       `json:"supports_vision"`
	SupportsReasoning bool       `json:"supports_reasoning"`
	IntelligenceIndex *float64   `json:"intelligence_index,omitempty"`
	ReleaseDate       *string    `json:"release_date,omitempty"`
	CreatedAt         *time.Time `json:"-"`
	UpdatedAt         *time.Time `json:"-"`

	Pricing       []ModelPricing      `json:"pricing,omitzero" model:"has_many,foreign_key=model_id"`
	PlanEstimates []PlanModelEstimate `json:"plan_estimates,omitzero" model:"has_many,foreign_key=model_id"`
}

// TableName maps AIModel to the normalized models table.
func (AIModel) TableName() string {
	return "models"
}
