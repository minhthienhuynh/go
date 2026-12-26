export interface Provider {
    id: string;
    name: string;
}

export interface PlanLimitsPercent {
    '5h': number | null;
    weekly: number | null;
    monthly: number;
}

export interface Plan {
    id: string;
    provider_id: string;
    name: string;
    monthly_price_usd: number;
    monthly_credit_usd: number;
    has_api_access: boolean;
    limit_5h_usd?: number | null;
    limit_weekly_usd?: number | null;
    limit_monthly_usd: number;
    limit_5h_percent?: number | null;
    limit_weekly_percent?: number | null;
    limit_monthly_percent?: number | null;
}

export interface AIModel {
    id: string;
    slug?: string;
    name: string;
    context_window?: number | null;
    output_limit?: number | null;
    supports_text: boolean;
    supports_vision: boolean;
    supports_reasoning: boolean;
    intelligence_index?: number | null;
    release_date?: string | null;
}

export interface PricingWindow {
    /** ISO weekdays: 1 = Mon … 7 = Sun. */
    days: number[];
    start_minute_utc: number;
    end_minute_utc: number;
}

export interface ModelPricing {
    provider_id: string;
    model_id: string;
    tier: string;
    peak_schedule?: string | null;
    peak_windows?: PricingWindow[] | null;
    input: number;
    output: number;
    cache_read: number;
    cache_write?: number | null;
}

export interface PlanModelEstimate {
    plan_id: string;
    model_id: string;
    monthly_credits_usd: number;
    est_per_5h?: number | null;
    est_per_week?: number | null;
    est_per_month?: number | null;
    boost_multiple?: number | null;
    base_est_per_month?: number | null;
    source_url?: string | null;
    fetched_at?: string | null;
}

export interface DatabasePayload {
    providers: Provider[];
    plans: Plan[];
    models: AIModel[];
    pricing: ModelPricing[];
    plan_models: PlanModelEstimate[];
}

export interface ModelMapGap {
    provider: string;
    rawId: string;
}

export interface ModelMapProviderID {
    provider: string;
    rawId: string;
}

export interface ModelMapEntry {
    canonicalId: string;
    rawIds: ModelMapProviderID[];
}

export interface SyncResult {
    database: DatabasePayload;
    fetchedAt: string;
    rolledBack: boolean;
    syncError?: string | null;
    mappingGaps?: ModelMapGap[];
}

export interface PageProps extends SyncResult {
    modelMap?: ModelMapEntry[];
    refreshUrl: string;
    csrfToken?: string;
}
