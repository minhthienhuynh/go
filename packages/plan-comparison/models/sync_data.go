package models

// ProviderSyncData holds a single provider's normalized plans, models, pricing, and estimates.
type ProviderSyncData struct {
	Provider   Provider
	Plans      []Plan
	Models     []AIModel
	Pricing    []ModelPricing
	PlanModels []PlanModelEstimate
}

// DatabasePayload wraps ProviderSyncData into a DatabasePayload for storage.
func (d ProviderSyncData) DatabasePayload() DatabasePayload {
	return DatabasePayload{
		Providers:  []Provider{d.Provider},
		Plans:      d.Plans,
		Models:     d.Models,
		Pricing:    d.Pricing,
		PlanModels: d.PlanModels,
	}
}
