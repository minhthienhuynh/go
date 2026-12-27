package models

import (
	"time"

	"go.laravel.com/db"
)

// DatabasePayload holds the relational dataset rendered by the frontend and stored in snapshots.
type DatabasePayload struct {
	Providers  []Provider          `json:"providers"`
	Plans      []Plan              `json:"plans"`
	Models     []AIModel           `json:"models"`
	Pricing    []ModelPricing      `json:"pricing"`
	PlanModels []PlanModelEstimate `json:"plan_models"`
}

// Normalized returns a copy of the payload with empty slices instead of nil slices so JSON omits no keys.
func (p DatabasePayload) Normalized() DatabasePayload {
	out := DatabasePayload{
		Providers:  []Provider{},
		Plans:      []Plan{},
		Models:     []AIModel{},
		Pricing:    []ModelPricing{},
		PlanModels: []PlanModelEstimate{},
	}
	if len(p.Providers) > 0 {
		out.Providers = append(out.Providers, p.Providers...)
	}
	if len(p.Plans) > 0 {
		out.Plans = append(out.Plans, p.Plans...)
	}
	if len(p.Models) > 0 {
		out.Models = append(out.Models, p.Models...)
	}
	if len(p.Pricing) > 0 {
		out.Pricing = append(out.Pricing, p.Pricing...)
	}
	if len(p.PlanModels) > 0 {
		out.PlanModels = append(out.PlanModels, p.PlanModels...)
	}
	return out
}

// PlanSnapshot represents a versioned backup of synced data persisted in plan_comparison_plan_snapshots.
type PlanSnapshot struct {
	ID         int64                    `json:"id"`
	Version    int64                    `json:"version"`
	FetchedAt  time.Time                `json:"fetched_at"`
	RolledBack bool                     `json:"rolled_back"`
	ModelCount int64                    `json:"model_count"`
	Payload    db.JSON[DatabasePayload] `json:"payload"`
	CreatedAt  time.Time                `json:"created_at"`
}

// TableName maps PlanSnapshot to the plan_comparison_plan_snapshots table.
func (PlanSnapshot) TableName() string {
	return "plan_comparison_plan_snapshots"
}

// SyncResult represents the outcome of a sync or page-load operation.
type SyncResult struct {
	Database    DatabasePayload `json:"database"`
	FetchedAt   string          `json:"fetchedAt"`
	RolledBack  bool            `json:"rolledBack"`
	SyncError   *string         `json:"syncError,omitempty"`
	MappingGaps []ModelMapGap   `json:"mappingGaps,omitempty"`
}
