import { estimateProfileValues } from './estimate-profile';
import type { EstimateProfile } from './estimate-profile';
import { resolveTimeOfDayRates } from './model-info';
import { PLAN_COMPARISON_PLANS, resolvePlanMeta } from './plan-colors';
import type { PlanComparisonPlanMeta } from './plan-colors';
import { rankModels } from './search';
import type { SortableModelRow } from './sort';
import type {
    AIModel,
    DatabasePayload,
    ModelMapEntry,
    ModelMapGap,
    ModelPricing,
    Plan,
    PlanLimitsPercent,
    PlanModelEstimate,
} from './types';

export const DEFAULT_OLD_BEFORE = '2026-09-02';
export const DEFAULT_INTEL_THRESHOLD = 24;

export interface PlanFunding {
    credit: number | null;
    request: number | null;
    boostMultiple: number | null;
    baseRequest: number | null;
}

export type QuotaKind = 'flat' | 'peak-split';

export interface PlanQuota {
    kind: QuotaKind;
    nativeCredit: number;
    creditFloor: number;
    creditCeiling: number;
    requestFloor: number | null;
    requestCeiling: number | null;
    baseRequestFloor: number | null;
    baseRequestCeiling: number | null;
}

interface ModelPricingPair {
    standard: ModelPricing | null;
    peak: ModelPricing | null;
    offPeak: ModelPricing | null;
}

export interface EnrichedModelRow extends SortableModelRow {
    model: AIModel;
    label: string;
    pricing: ModelPricing | null;
    peakPricing: ModelPricing | null;
    offPeakPricing: ModelPricing | null;
    pricingByProvider: Record<string, ModelPricingPair>;
    funding: Record<string, PlanFunding>;
    quota: Record<string, PlanQuota>;
}

export interface PlanCard {
    id: string;
    name: string;
    label: string;
    color: string;
    price: number;
    limitPercent?: PlanLimitsPercent;
    modelCount: number;
    creditRange: { min: number; max: number } | null;
}

interface NormalizedPlanComparisonData {
    planCards: PlanCard[];
    selectedPlans: PlanComparisonPlanMeta[];
    creditRows: EnrichedModelRow[];
    dotRows: EnrichedModelRow[];
    skippedModelNames: string[];
    noRequestModelNames: string[];
}

export interface PlanComparisonFilters {
    hideOldModels: boolean;
    oldBefore: string;
    hideLowIntel: boolean;
    intelThreshold: number;
    /** Free-text model search; matches are ANDed with the other filters. */
    searchQuery?: string;
}

export type PlanSelection = Record<string, boolean>;

export function defaultPlanSelection(plans?: Plan[]): PlanSelection {
    const keys = plans?.length ? plans.map((p) => p.id) : PLAN_COMPARISON_PLANS.map((p) => p.planId);
    return Object.fromEntries(keys.map((id) => [id, true]));
}

const PREFERRED_PRICING_PROVIDERS = ['opencode', 'command-code'] as const;

function groupPricingByModelAndProvider(pricing: ModelPricing[]): Map<string, Map<string, ModelPricingPair>> {
    const byModelAndProvider = new Map<string, Map<string, ModelPricingPair>>();
    for (const entry of pricing) {
        let byProvider = byModelAndProvider.get(entry.model_id);
        if (!byProvider) {
            byProvider = new Map<string, ModelPricingPair>();
            byModelAndProvider.set(entry.model_id, byProvider);
        }
        let pair = byProvider.get(entry.provider_id);
        if (!pair) {
            pair = { standard: null, peak: null, offPeak: null };
            byProvider.set(entry.provider_id, pair);
        }
        if (entry.tier === 'standard' && !pair.standard) {
            pair.standard = entry;
        } else if (entry.tier === 'peak' && !pair.peak) {
            pair.peak = entry;
        } else if (entry.tier === 'off_peak' && !pair.offPeak) {
            pair.offPeak = entry;
        }
    }
    return byModelAndProvider;
}

function buildPricingByModel(
    byModelAndProvider: Map<string, Map<string, ModelPricingPair>>,
): Map<string, ModelPricingPair> {
    const index = new Map<string, ModelPricingPair>();
    for (const [modelId, byProvider] of byModelAndProvider.entries()) {
        let chosen: ModelPricingPair | undefined;
        for (const providerId of PREFERRED_PRICING_PROVIDERS) {
            const candidate = byProvider.get(providerId);
            if (candidate && (candidate.standard || candidate.peak || candidate.offPeak)) {
                chosen = candidate;
                break;
            }
        }
        if (!chosen) {
            for (const candidate of byProvider.values()) {
                if (candidate.standard || candidate.peak || candidate.offPeak) {
                    chosen = candidate;
                    break;
                }
            }
        }
        if (chosen) {
            index.set(modelId, chosen);
        }
    }
    return index;
}

const PRICING_FALLBACK_MODEL_ID: Record<string, string> = {
    'deepseek-v4.1-flash': 'deepseek-v4.1-flash-1214',
    'deepseek-v4.1-flash-1017': 'deepseek-v4.1-flash-1214',
};

// Each plan keeps its own provider's model price; every recompute profile
// takes that provider's off-peak tier (offPeak ?? standard ?? peak). Providers
// that retired older V4.1 Flash IDs bill them at 1214 rates, so only when the
// plan provider has no price for that exact model do we borrow its 1214 price.
function planProviderPricing(
    byModelAndProvider: Map<string, Map<string, ModelPricingPair>>,
    providerId: string,
    modelId: string,
): ModelPricing | null {
    const pick = (id: string): ModelPricing | null => {
        const pair = byModelAndProvider.get(id)?.get(providerId);
        if (!pair) return null;
        return pair.offPeak ?? pair.standard ?? pair.peak;
    };
    const own = pick(modelId);
    if (own) return own;
    const fallbackModelId = PRICING_FALLBACK_MODEL_ID[modelId];
    return fallbackModelId ? pick(fallbackModelId) : null;
}

const REFERENCE_REQUEST_MIX = { input: 2000, cache: 8000, output: 1000 } as const;

function referenceRequestCost(pricing: ModelPricing): number {
    return (
        (REFERENCE_REQUEST_MIX.input * pricing.input +
            REFERENCE_REQUEST_MIX.cache * pricing.cache_read +
            REFERENCE_REQUEST_MIX.output * pricing.output) /
        1_000_000
    );
}

function providerPairForModel(
    byModelAndProvider: Map<string, Map<string, ModelPricingPair>>,
    providerId: string,
    modelId: string,
): ModelPricingPair | null {
    const own = byModelAndProvider.get(modelId)?.get(providerId);
    if (own) return own;
    const fallbackModelId = PRICING_FALLBACK_MODEL_ID[modelId];
    return fallbackModelId ? (byModelAndProvider.get(fallbackModelId)?.get(providerId) ?? null) : null;
}

type PlanQuotaRates =
    | { kind: 'flat'; rate: ModelPricing }
    | { kind: 'peak-split'; peak: ModelPricing; offPeak: ModelPricing; peakCost: number; offPeakCost: number };

function planQuotaRates(pair: ModelPricingPair | null | undefined): PlanQuotaRates | null {
    if (!pair) return null;
    const rate = pair.offPeak ?? pair.standard ?? pair.peak;
    if (!rate) return null;
    const rates = resolveTimeOfDayRates(pair);
    if (rates?.offPeak) {
        const peakCost = referenceRequestCost(rates.peak);
        const offPeakCost = referenceRequestCost(rates.offPeak);
        if (
            Number.isFinite(peakCost) &&
            Number.isFinite(offPeakCost) &&
            peakCost > 0 &&
            offPeakCost > 0 &&
            peakCost > offPeakCost
        ) {
            return { kind: 'peak-split', peak: rates.peak, offPeak: rates.offPeak, peakCost, offPeakCost };
        }
    }
    return { kind: 'flat', rate };
}

function nativeRequestAnchorsPeak(pair: ModelPricingPair | null | undefined): boolean {
    const peakOwnsWindows = (pair?.peak?.peak_windows?.length ?? 0) > 0;
    const standardOwnsWindows = (pair?.standard?.peak_windows?.length ?? 0) > 0;
    return standardOwnsWindows && !peakOwnsWindows;
}

function sharesOf(plan: Plan): PlanLimitsPercent | undefined {
    if (plan.limit_5h_percent != null || plan.limit_weekly_percent != null || plan.limit_monthly_percent != null) {
        return {
            '5h': plan.limit_5h_percent ?? null,
            weekly: plan.limit_weekly_percent ?? null,
            monthly: plan.limit_monthly_percent ?? 100,
        };
    }

    const pool = plan.monthly_credit_usd;
    if (!(pool > 0)) return undefined;

    const share = (value: number): number => Math.round((value / pool) * 1000) / 10;
    const optional = (value: number | null | undefined): number | null => (value == null ? null : share(value));

    return {
        '5h': optional(plan.limit_5h_usd),
        weekly: optional(plan.limit_weekly_usd),
        monthly: share(plan.limit_monthly_usd),
    };
}

function isLowIntel(model: AIModel, intelThreshold: number): boolean {
    return model.intelligence_index == null || model.intelligence_index < intelThreshold;
}

function isOld(model: AIModel, oldBefore: string): boolean {
    return model.release_date == null || model.release_date < oldBefore;
}

function orderedPlanMetas(plans: Plan[]): PlanComparisonPlanMeta[] {
    const registryOrder = new Map(PLAN_COMPARISON_PLANS.map((meta, index) => [meta.planId, index]));
    const sorted = [...plans].sort((a, b) => {
        const ra = registryOrder.get(a.id);
        const rb = registryOrder.get(b.id);
        if (ra != null && rb != null) return ra - rb;
        if (ra != null) return -1;
        if (rb != null) return 1;
        return 0;
    });
    return sorted.map((plan, idx) => resolvePlanMeta(plan, idx));
}

function uniqueModelLabels(models: AIModel[]): Map<string, string> {
    const baseLabels = new Map(models.map((model) => [model.id, model.name.trim() || model.id]));
    const counts = new Map<string, number>();
    for (const label of baseLabels.values()) {
        counts.set(label, (counts.get(label) ?? 0) + 1);
    }
    const labels = new Map<string, string>();
    for (const model of models) {
        const label = baseLabels.get(model.id)!;
        labels.set(model.id, (counts.get(label) ?? 0) > 1 ? `${label} (${model.id})` : label);
    }
    return labels;
}

interface ModelMapRow {
    canonicalId: string;
    provider: string;
    rawId: string;
    isGap: boolean;
}

export function modelMapRows(entries: readonly ModelMapEntry[], gaps: readonly ModelMapGap[]): ModelMapRow[] {
    const gapKeys = new Set(gaps.map((gap) => `${gap.provider}:${gap.rawId}`));
    const rows: ModelMapRow[] = [];
    for (const entry of entries) {
        for (const raw of entry.rawIds) {
            rows.push({
                canonicalId: entry.canonicalId,
                provider: raw.provider,
                rawId: raw.rawId,
                isGap: gapKeys.has(`${raw.provider}:${raw.rawId}`),
            });
        }
    }
    return rows;
}

function positiveFiniteOrNull(value: number | null | undefined): number | null {
    return value != null && Number.isFinite(value) && value > 0 ? value : null;
}

function inferredDealMultiple(total: number | null, base: number | null): number | null {
    if (total == null || base == null || base <= 0 || total <= base) return null;
    const ratio = Math.round((total / base) * 100) / 100;
    return ratio > 1 ? ratio : null;
}

export function normalizePlanComparisonDatabase(
    db: DatabasePayload,
    filters: PlanComparisonFilters,
    selection?: PlanSelection,
    estimateProfile: EstimateProfile = 'native',
): NormalizedPlanComparisonData {
    const planModelIndex = new Map<string, PlanModelEstimate>();
    for (const row of db.plan_models) {
        planModelIndex.set(`${row.plan_id}:${row.model_id}`, row);
    }

    const planDataById = new Map(db.plans.map((plan) => [plan.id, plan]));
    const providerNameById = new Map(db.providers.map((provider) => [provider.id, provider.name]));
    const availablePlans = orderedPlanMetas(db.plans);
    const resolvedSelection = selection ?? defaultPlanSelection(db.plans);
    const pricingByModelAndProvider = groupPricingByModelAndProvider(db.pricing);
    const pricingByModel = buildPricingByModel(pricingByModelAndProvider);

    const selectedPlans = availablePlans.filter((plan) => resolvedSelection[plan.planId] !== false);

    const computeFunding = (meta: PlanComparisonPlanMeta, modelId: string, profile: EstimateProfile): PlanFunding => {
        const pm = planModelIndex.get(`${meta.planId}:${modelId}`);
        if (!pm) return { credit: null, request: null, boostMultiple: null, baseRequest: null };
        const credit = pm.monthly_credits_usd;
        // Enforce > 0 so d3.scaleLog() never receives <= 0.
        const nativeReq = positiveFiniteOrNull(pm.est_per_month);
        const backendBase = positiveFiniteOrNull(pm.base_est_per_month);
        const backendMultiple = positiveFiniteOrNull(pm.boost_multiple);
        const boostMultiple = backendMultiple != null && backendMultiple > 1 ? backendMultiple : null;

        if (profile === 'native') {
            if (boostMultiple != null) {
                return {
                    credit,
                    request: nativeReq,
                    boostMultiple,
                    baseRequest: backendBase ?? (nativeReq != null ? nativeReq / boostMultiple : null),
                };
            }
            const dealMultiple = inferredDealMultiple(nativeReq, backendBase);
            return {
                credit,
                request: nativeReq,
                boostMultiple: dealMultiple,
                baseRequest: dealMultiple != null ? backendBase : nativeReq,
            };
        }

        const planPricing = planProviderPricing(pricingByModelAndProvider, meta.providerId, modelId);
        if (planPricing == null) {
            return computeFunding(meta, modelId, 'native');
        }

        // Apply stored boost by scaling budget itself (budget x multiple) so
        // profile rounding runs on boosted budget rather than rounded output.
        const budgetForTotal = boostMultiple != null ? credit * boostMultiple : credit;
        const request = estimateProfileValues(profile, budgetForTotal, planPricing, nativeReq, modelId);
        const baseRequest =
            boostMultiple != null
                ? (estimateProfileValues(profile, credit, planPricing, nativeReq, modelId) ?? request)
                : request;
        return { credit, request, boostMultiple, baseRequest };
    };

    const fundingOf = (modelId: string): Record<string, PlanFunding> => {
        const out: Record<string, PlanFunding> = {};
        for (const plan of availablePlans) {
            out[plan.planId] = computeFunding(plan, modelId, estimateProfile);
        }
        return out;
    };

    const computeQuota = (
        meta: PlanComparisonPlanMeta,
        modelId: string,
        funding: PlanFunding | undefined,
    ): PlanQuota => {
        const pm = planModelIndex.get(`${meta.planId}:${modelId}`);
        const rawCredit = pm?.monthly_credits_usd;
        const credit = rawCredit != null && Number.isFinite(rawCredit) && rawCredit > 0 ? rawCredit : 0;
        const requestCeiling = positiveFiniteOrNull(funding?.request);
        const baseCeilingRaw = positiveFiniteOrNull(funding?.baseRequest) ?? requestCeiling;
        const baseRequestCeiling =
            baseCeilingRaw != null && requestCeiling != null && baseCeilingRaw > requestCeiling
                ? requestCeiling
                : baseCeilingRaw;

        const rawFlat = (): PlanQuota => ({
            kind: 'flat',
            nativeCredit: credit,
            creditFloor: credit,
            creditCeiling: credit,
            requestFloor: requestCeiling,
            requestCeiling,
            baseRequestFloor: baseRequestCeiling,
            baseRequestCeiling,
        });

        if (!(credit > 0) || !pm) return rawFlat();

        const pair = providerPairForModel(pricingByModelAndProvider, meta.providerId, modelId);
        const rates = planQuotaRates(pair);
        if (!rates || rates.kind === 'flat') return rawFlat();

        // Published monthly quota is fixed; only request counts vary with peak/off-peak rates.
        if (requestCeiling == null) {
            return {
                kind: 'peak-split',
                nativeCredit: credit,
                creditFloor: credit,
                creditCeiling: credit,
                requestFloor: null,
                requestCeiling: null,
                baseRequestFloor: null,
                baseRequestCeiling: null,
            };
        }

        const clampRequest = (value: number | null, fallback: number | null, ceiling: number | null): number | null => {
            const candidate = positiveFiniteOrNull(value) ?? fallback;
            if (candidate == null) return null;
            if (ceiling != null && candidate > ceiling) return ceiling;
            return candidate;
        };

        const costRatio = rates.offPeakCost / rates.peakCost;
        const peakOverOff = rates.peakCost / rates.offPeakCost;
        let requestFloor: number | null;
        let requestCeilingValue: number | null;
        let baseRequestFloor: number | null;
        let baseRequestCeilingValue: number | null;

        if (estimateProfile === 'native') {
            if (nativeRequestAnchorsPeak(pair)) {
                // Token Harbor style: stored native estimate uses the standard (peak) rate.
                requestFloor = requestCeiling;
                requestCeilingValue = requestCeiling * peakOverOff;
                const baseFloor = baseRequestCeiling ?? requestCeiling;
                baseRequestFloor = baseFloor;
                baseRequestCeilingValue = baseFloor * peakOverOff;
            } else {
                // OpenCode / Command Code / OpenKodo style: stored estimate uses the off-peak base rate.
                requestCeilingValue = requestCeiling;
                requestFloor = requestCeiling * costRatio;
                const baseCeil = baseRequestCeiling ?? requestCeiling;
                baseRequestCeilingValue = baseCeil;
                baseRequestFloor = baseCeil * costRatio;
            }
        } else {
            const nativeReq = positiveFiniteOrNull(pm.est_per_month);
            const backendMultiple = positiveFiniteOrNull(pm.boost_multiple);
            const boostMultiple = backendMultiple != null && backendMultiple > 1 ? backendMultiple : null;
            const budgetForTotal = boostMultiple != null ? credit * boostMultiple : credit;
            const peakFloor = estimateProfileValues(estimateProfile, budgetForTotal, rates.peak, nativeReq, modelId);
            requestCeilingValue = requestCeiling;
            requestFloor = clampRequest(peakFloor, requestCeiling * costRatio, requestCeiling);
            const baseCeil = baseRequestCeiling ?? requestCeiling;
            const basePeakFloor = estimateProfileValues(estimateProfile, credit, rates.peak, nativeReq, modelId);
            baseRequestCeilingValue = baseCeil;
            baseRequestFloor = clampRequest(basePeakFloor, baseCeil * costRatio, baseCeil);
        }

        return {
            kind: 'peak-split',
            nativeCredit: credit,
            creditFloor: credit,
            creditCeiling: credit,
            requestFloor,
            requestCeiling: requestCeilingValue,
            baseRequestFloor,
            baseRequestCeiling: baseRequestCeilingValue,
        };
    };

    const quotaOf = (modelId: string, funding: Record<string, PlanFunding>): Record<string, PlanQuota> => {
        const out: Record<string, PlanQuota> = {};
        for (const plan of availablePlans) {
            out[plan.planId] = computeQuota(plan, modelId, funding[plan.planId]);
        }
        return out;
    };

    const fundedByAny = (row: EnrichedModelRow): boolean =>
        availablePlans.some((plan) => row.funding[plan.planId]?.credit != null);
    const fundedBySelected = (row: EnrichedModelRow): boolean =>
        selectedPlans.some((plan) => row.funding[plan.planId]?.credit != null);
    const requestedBySelected = (row: EnrichedModelRow): boolean =>
        selectedPlans.some((plan) => {
            const req = row.funding[plan.planId]?.request;
            return req != null && req > 0;
        });

    const visibleModels = db.models.filter((model) => {
        if (filters.hideOldModels && isOld(model, filters.oldBefore)) return false;
        if (filters.hideLowIntel && isLowIntel(model, filters.intelThreshold)) return false;
        return true;
    });

    const searchedModels = filters.searchQuery ? rankModels(visibleModels, filters.searchQuery) : visibleModels;
    const modelLabels = uniqueModelLabels(searchedModels);

    const enrichedRows: EnrichedModelRow[] = searchedModels.map((model) => {
        const pair = pricingByModel.get(model.id);
        const standard = pair?.standard ?? null;
        const peak = pair?.peak ?? null;
        const parsedRelease = model.release_date ? Date.parse(model.release_date) : Number.NaN;
        const funding = fundingOf(model.id);
        return {
            model,
            label: modelLabels.get(model.id) ?? model.name,
            release: Number.isNaN(parsedRelease) ? null : parsedRelease,
            name: model.name,
            context: model.context_window ?? null,
            intelligence: model.intelligence_index ?? null,
            inputPrice: standard ? standard.input : null,
            pricing: standard,
            peakPricing: peak,
            offPeakPricing: pair?.offPeak ?? null,
            pricingByProvider: Object.fromEntries(pricingByModelAndProvider.get(model.id) ?? []),
            funding,
            quota: quotaOf(model.id, funding),
        };
    });

    const creditRows = enrichedRows.filter(fundedBySelected);
    const dotRows = creditRows.filter(requestedBySelected);

    const skippedModelNames = enrichedRows.filter((row) => !fundedByAny(row)).map((row) => row.label);

    const noRequestModelNames = creditRows.filter((row) => !requestedBySelected(row)).map((row) => row.label);

    const planStatsById = new Map<
        string,
        { modelCount: number; minCredit: number; maxCredit: number; hasCredit: boolean }
    >();
    for (const pm of db.plan_models) {
        let stats = planStatsById.get(pm.plan_id);
        if (!stats) {
            stats = { modelCount: 0, minCredit: Infinity, maxCredit: -Infinity, hasCredit: false };
            planStatsById.set(pm.plan_id, stats);
        }
        stats.modelCount += 1;
        if (pm.monthly_credits_usd > 0) {
            stats.hasCredit = true;
            if (pm.monthly_credits_usd < stats.minCredit) stats.minCredit = pm.monthly_credits_usd;
            if (pm.monthly_credits_usd > stats.maxCredit) stats.maxCredit = pm.monthly_credits_usd;
        }
    }

    const planCards: PlanCard[] = availablePlans
        .map((meta): PlanCard | null => {
            const data = planDataById.get(meta.planId);
            if (!data) return null;
            const stats = planStatsById.get(data.id);
            const creditRange = stats && stats.hasCredit ? { min: stats.minCredit, max: stats.maxCredit } : null;
            return {
                id: data.id,
                name: data.name,
                label: meta.label,
                color: meta.color,
                price: data.monthly_price_usd,
                limitPercent: sharesOf(data),
                modelCount: stats?.modelCount ?? 0,
                creditRange,
            };
        })
        .filter((card): card is PlanCard => card != null)
        .sort((a, b) => {
            const aPlan = planDataById.get(a.id);
            const bPlan = planDataById.get(b.id);
            const aProvider = providerNameById.get(aPlan?.provider_id ?? '') ?? aPlan?.provider_id ?? '';
            const bProvider = providerNameById.get(bPlan?.provider_id ?? '') ?? bPlan?.provider_id ?? '';
            const providerOrder = aProvider.localeCompare(bProvider);
            if (providerOrder !== 0) return providerOrder;
            return a.price - b.price;
        });

    return {
        planCards,
        selectedPlans,
        creditRows,
        dotRows,
        skippedModelNames,
        noRequestModelNames,
    };
}
