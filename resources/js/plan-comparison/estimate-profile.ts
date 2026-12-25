export type EstimateProfile = 'native' | 'commandcode' | 'openkodo' | 'tokenharbor' | 'opencode';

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
 * boost windows belong here; effective-priced models (e.g. 1017/1214) already
 * carry their discounted unit prices in `pricing` and compute directly from
 * budget and price.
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

// OpenCode shape overrides are keyed by bare API id in the Console script,
// while frontend model ids are canonical DB ids; resolve known divergences.
const OPENCODE_SHAPE_ALIASES: Record<string, string> = {
    'deepseek-v4.1-flash-1017': 'deepseek-v4.1-flash',
    'deepseek-v4.1-flash-1214': 'deepseek-v4.1-flash',
    'hy4.1-flash': 'hy4-flash',
    'muse-spark-1.2': 'muse-spark-1.2-contributor',
    'muse-spark-1.3': 'muse-spark-1.3-contributor',
};

interface OpenCodeShape {
    input: number;
    cached: number;
    output: number;
}

const DEFAULT_OPENCODE_SHAPE: OpenCodeShape = { input: 800, cached: 65000, output: 250 };

// Transcribed from the backend OpenCode estimator (crawl/opencode/estimates.go).
const OPENCODE_SHAPES: Record<string, OpenCodeShape> = {
    'grok-4.7': { input: 390, cached: 32500, output: 120 },
    'glm-5.3-flash': { input: 1000, cached: 55000, output: 200 },
    'glm-5.3': { input: 700, cached: 52000, output: 150 },
    'glm-5.4': { input: 700, cached: 52000, output: 150 },
    'glm-5.2': { input: 700, cached: 52000, output: 150 },
    'gpt-6-luna': { input: 1000, cached: 50000, output: 220 },
    'gpt-5.6-luna': { input: 1000, cached: 50000, output: 220 },
    'claude-haiku-5-5': { input: 1100, cached: 55000, output: 240 },
    'kimi-k3.1-pro': { input: 1050, cached: 76500, output: 300 },
    'kimi-k3': { input: 1050, cached: 76500, output: 300 },
    'longcat-2.5': { input: 920, cached: 88900, output: 200 },
    'step-5': { input: 1000, cached: 55000, output: 200 },
    'step-5-preview': { input: 1000, cached: 55000, output: 200 },
    'deepseek-v4.1-flash': { input: 410, cached: 71300, output: 310 },
    'deepseek-v4-pro': { input: 750, cached: 82000, output: 290 },
    'minimax-m3.1-flash': { input: 500, cached: 49400, output: 360 },
    'minimax-m3': { input: 510, cached: 56000, output: 190 },
    'minimax-m4': { input: 510, cached: 56000, output: 190 },
    'muse-spark-1.3-contributor': { input: 620, cached: 71400, output: 300 },
    'muse-spark-1.2-contributor': { input: 620, cached: 71400, output: 300 },
    'mimo-v2.6-flash': { input: 830, cached: 71500, output: 295 },
    'mimo-v2.6-pro': { input: 790, cached: 86000, output: 305 },
    'qwen4-max': { input: 420, cached: 66000, output: 200 },
    'qwen3.8-max': { input: 420, cached: 66000, output: 200 },
    'qwen3.8-flash': { input: 600, cached: 58000, output: 200 },
    'qwen3.7-plus': { input: 500, cached: 57000, output: 190 },
    hy4: { input: 830, cached: 71500, output: 295 },
    'hy4-flash': { input: 410, cached: 71300, output: 310 },
};

export function openKodoCostMicros(p: StandardPricingLike): number {
    return Math.round((10000 * toMicros(p.input) + 90000 * toMicros(p.cache_read) + 500 * toMicros(p.output)) / 1e6);
}

function roundSig(n: number): number {
    if (n === 0 || !Number.isFinite(n)) return n;
    const t = 10 ** Math.max(0, Math.floor(Math.log10(n)) - 2);
    return Math.round(n / t) * t;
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
        // and trusts the stored boost/base instead of re-evaluating deal
        // windows at view time.
        return { request: nativeEst, baseRequest: nativeBase ?? nativeEst };
    }

    if (profile === 'opencode' && providerId === 'opencode' && nativeEst != null) {
        // Backend OpenCode estimates already replicate the Console script
        // exactly (per-5h roundSig, then windows), so anchor on them instead
        // of recomputing with monthly rounding drift.
        return { request: nativeEst, baseRequest: nativeBase ?? nativeEst };
    }

    if (profile === 'commandcode' && providerId === 'command-code' && nativeEst != null) {
        // Backend Command Code estimates use per-row shapes/budgets from the
        // site tables, which cannot be recomputed from pricing alone, so
        // anchor on them like the OpenCode/Token Harbor profiles.
        return { request: nativeEst, baseRequest: nativeBase ?? nativeEst };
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
        const cost = (2000 * pricing.input + 8000 * pricing.cache_read + 1000 * pricing.output) / 1e6;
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

    if (profile === 'opencode') {
        const apiId = OPENCODE_SHAPE_ALIASES[modelId.toLowerCase()] ?? modelId.toLowerCase();
        const shape = OPENCODE_SHAPES[apiId] ?? DEFAULT_OPENCODE_SHAPE;
        const cacheRead = pricing.cache_read ?? pricing.input;
        const cost = (shape.input * pricing.input + shape.cached * cacheRead + shape.output * pricing.output) / 1e6;
        if (!Number.isFinite(cost) || cost <= 0) return fallback;
        // Mirror the backend: round the per-5h count (oi = 0.2 for both OC
        // plans), then derive the month as round3(req5h * 5).
        const request = Number((roundSig((0.2 * budgetUsd) / cost) * 5).toPrecision(3));
        return { request, baseRequest: request };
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
