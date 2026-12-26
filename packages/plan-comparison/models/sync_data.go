package models

// ModelMapGap records a provider raw model ID that has no explicit alias in
// crawl/modelmap and should be reviewed manually.
type ModelMapGap struct {
	Provider string `json:"provider"`
	RawID    string `json:"rawId"`
}

// ModelMapProviderID is one provider's raw ID for a canonical model.
type ModelMapProviderID struct {
	Provider string `json:"provider"`
	RawID    string `json:"rawId"`
}

// ModelMapEntry is a canonical model ID with all known provider raw-ID aliases.
type ModelMapEntry struct {
	CanonicalID string               `json:"canonicalId"`
	RawIDs      []ModelMapProviderID `json:"rawIds"`
}

// ProviderSyncData holds a single provider's normalized plans, models, pricing, and estimates.
type ProviderSyncData struct {
	Provider    Provider
	Plans       []Plan
	Models      []AIModel
	Pricing     []ModelPricing
	PlanModels  []PlanModelEstimate
	MappingGaps []ModelMapGap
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
