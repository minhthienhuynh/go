export type EstimateProfile = 'native' | 'commandcode' | 'openkodo';

export interface StandardPricingLike {
    input: number;
    output: number;
    cache_read: number;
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

export function estimateRequests(
    profile: EstimateProfile,
    budgetUsd: number,
    pricing: StandardPricingLike | null,
    nativeEst: number | null,
    modelId: string,
): number | null {
    if (profile === 'native' || pricing == null) return nativeEst;
    if (!Number.isFinite(budgetUsd) || budgetUsd <= 0) return nativeEst;

    if (profile === 'openkodo') {
        const costMicros = openKodoCostMicros(pricing);
        if (costMicros <= 0) return nativeEst;
        const budgetMicros = Math.round(budgetUsd * 1e6);
        return weTruncate2Sig(Math.floor(budgetMicros / costMicros));
    }

    const outTok = commandCodeOutputTokens(modelId);
    const cost = (800 * pricing.input + outTok * pricing.output + 50000 * pricing.cache_read) / 1e6;
    if (!Number.isFinite(cost) || cost <= 0) return nativeEst;
    return Number((budgetUsd / cost).toPrecision(3));
}
