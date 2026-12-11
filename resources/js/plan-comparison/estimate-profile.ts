export type EstimateProfile = 'native' | 'commandcode' | 'openkodo' | 'tokenharbor';

export interface StandardPricingLike {
    input: number;
    output: number;
    cache_read: number;
    cache_write?: number | null;
}

export interface EstimateProfileValues {
    request: number | null;
    baseRequest: number | null;
}

export interface TokenHarborDeal {
    multiple: number;
    /** ISO instant window [from, until), mirroring script module 512376; omitted means always active. */
    from?: string;
    until?: string;
}

/**
 * Token Harbor active-deal registry, mirroring the backend adapter constants
 * (client script module 512376 at crawl-implementation time). Only allowance-rate
 * boosts belong here; promo-priced models (such as DS1017) already carry their
 * discounted unit prices in `pricing` and compute directly from budget and price.
 */
export const TOKEN_HARBOR_DEALS: Record<string, TokenHarborDeal> = {
    'glm-5.3-flash': { multiple: 2 },
    'deepseek-v4.1-flash': { multiple: 2, from: '2026-09-10T00:00:00Z', until: '2026-09-24T00:00:00Z' },
    'qwen3.8-flash': { multiple: 2, from: '2026-09-20T13:00:00Z', until: '2026-10-04T13:00:00Z' },
    'claude-haiku-5.5': { multiple: 2, from: '2026-10-08T00:00:00Z', until: '2026-10-15T13:00:00Z' },
};

const TOKEN_HARBOR_BOOST_RATES: Record<string, number> = {
    'glm-5.3-flash': 0.5,
    'deepseek-v4.1-flash': 0.5,
    'qwen3.8-flash': 0.5,
    'claude-haiku-5.5': 0.5,
};

/** Active deal multiple for a model at `now`, or null when no deal is active. */
export function activeDealMultiple(modelId: string, now: Date = new Date()): number | null {
    const deal = TOKEN_HARBOR_DEALS[modelId.toLowerCase()];
    if (!deal) return null;
    const t = now.getTime();
    if (deal.from != null && t < Date.parse(deal.from)) return null;
    if (deal.until != null && t >= Date.parse(deal.until)) return null;
    return deal.multiple;
}

function toMicros(usd: number): number {
    return Math.round(usd * 1e6);
}

export function openKodoCostMicros(p: StandardPricingLike): number {
    return Math.round((10000 * toMicros(p.input) + 90000 * toMicros(p.cache_read) + 500 * toMicros(p.output)) / 1e6);
}

export function weTruncate2Sig(n: number): number {
    if (n < 100) return n;
    const f = 10 ** (Math.floor(Math.log10(n)) - 1);
    return Math.floor(n / f) * f;
}

export function commandCodeOutputTokens(modelId: string): number {
    const id = modelId.toLowerCase();
    if (id.startsWith('minimax-')) return 125;
    if (id.startsWith('glm-')) return 150;
    if (id.startsWith('gpt-')) return 160;
    if (id.startsWith('claude-')) return 180;
    return 200;
}

export function estimateProfileValues(
    profile: EstimateProfile,
    budgetUsd: number,
    pricing: StandardPricingLike | null,
    nativeEst: number | null,
    modelId: string,
    now: Date = new Date(),
    providerId?: string,
    nativeBase?: number | null,
): EstimateProfileValues {
    const fallback: EstimateProfileValues = { request: nativeEst, baseRequest: nativeEst };
    if (profile === 'native') return fallback;
    if (!Number.isFinite(budgetUsd) || budgetUsd <= 0) return fallback;

    if (profile === 'tokenharbor' && providerId === 'tokenharbor' && nativeEst != null) {
        // Token Harbor's estimator reads server-side per-request costs, which do
        // not always reconcile with public unit prices (e.g. deepseek-v4.1-flash:
        // server cost .001856 vs .001812 derived from catalog prices). The
        // backend native estimate already replicates the script's costs map
        // exactly, so for Token Harbor's own plans this profile anchors on it
        // (stored base_est_per_month when present) instead of recomputing.
        const multiple = activeDealMultiple(modelId, now);
        const rate = multiple != null ? TOKEN_HARBOR_BOOST_RATES[modelId.toLowerCase()] : undefined;
        const base = nativeBase ?? (rate != null && rate > 0 && rate < 1 ? Math.floor(nativeEst * rate) : nativeEst);
        return rate != null && rate > 0 && rate < 1
            ? { request: Math.floor(base / rate), baseRequest: base }
            : { request: base, baseRequest: base };
    }

    if (pricing == null) return fallback;

    if (profile === 'openkodo') {
        const costMicros = openKodoCostMicros(pricing);
        if (costMicros <= 0) return fallback;
        const budgetMicros = Math.round(budgetUsd * 1e6);
        const request = weTruncate2Sig(Math.floor(budgetMicros / costMicros));
        return { request, baseRequest: request };
    }

    if (profile === 'tokenharbor') {
        const uncached = pricing.cache_write != null && pricing.cache_write > 0 ? pricing.cache_write : pricing.input;
        const cost = (2000 * uncached + 8000 * pricing.cache_read + 1000 * pricing.output) / 1e6;
        if (!Number.isFinite(cost) || cost <= 0) return fallback;
        const base = Math.floor(budgetUsd / cost);
        // Deals are Token Harbor's own: only its plans get the boost applied.
        // Other providers recompute with the TH shape but no deal uplift.
        const multiple = providerId === 'tokenharbor' ? activeDealMultiple(modelId, now) : null;
        const rate = multiple != null ? TOKEN_HARBOR_BOOST_RATES[modelId.toLowerCase()] : undefined;
        if (rate != null && rate > 0 && rate < 1) {
            return { request: Math.floor(base / rate), baseRequest: base };
        }
        return { request: base, baseRequest: base };
    }

    const outTok = commandCodeOutputTokens(modelId);
    const cost = (800 * pricing.input + outTok * pricing.output + 50000 * pricing.cache_read) / 1e6;
    if (!Number.isFinite(cost) || cost <= 0) return fallback;
    const request = Number((budgetUsd / cost).toPrecision(3));
    return { request, baseRequest: request };
}

export function estimateRequests(
    profile: EstimateProfile,
    budgetUsd: number,
    pricing: StandardPricingLike | null,
    nativeEst: number | null,
    modelId: string,
    now: Date = new Date(),
    providerId?: string,
    nativeBase?: number | null,
): number | null {
    return estimateProfileValues(profile, budgetUsd, pricing, nativeEst, modelId, now, providerId, nativeBase).request;
}
