import { estimateProfileValues } from './estimate-profile';
import type { EstimateProfile } from './estimate-profile';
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

export interface NormalizedPlanComparisonData {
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

// Each provider's `standard` row carries different time-of-day semantics:
// Token Harbor's standard is its peak price (off-peak is a separate discount
// row), while OC/CC/OK standard is the off-peak/base rate their estimators
// use. Cross-profile recompute must pick the tier from the plan's provider
// matching the profile's base semantics: peak for the Token Harbor profile,
// off-peak/base for the OpenCode/Command Code/OpenKodo profiles.
function profileEquivalentPricing(
    pair: ModelPricingPair | undefined,
    providerId: string,
    profile: EstimateProfile,
): ModelPricing | null {
    if (!pair) return null;
    if (profile === 'tokenharbor') {
        return providerId === 'tokenharbor' ? pair.standard : (pair.peak ?? pair.standard ?? pair.offPeak);
    }
    if (profile === 'native') return pair.standard;
    return providerId === 'tokenharbor'
        ? (pair.offPeak ?? pair.standard ?? pair.peak)
        : (pair.standard ?? pair.offPeak ?? pair.peak);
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

export interface ModelMapRow {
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

    const selectedPlans = availablePlans.filter((plan) => resolvedSelection[plan.planId] !== false);

    const getFunding = (meta: PlanComparisonPlanMeta, modelId: string): PlanFunding => {
        const pm = planModelIndex.get(`${meta.planId}:${modelId}`);
        if (!pm) return { credit: null, request: null, boostMultiple: null, baseRequest: null };
        // Enforce > 0 so d3.scaleLog() never receives <= 0.
        const nativeReq = positiveFiniteOrNull(pm.est_per_month);
        const providerPricing = profileEquivalentPricing(
            pricingByModelAndProvider.get(modelId)?.get(meta.providerId),
            meta.providerId,
            estimateProfile,
        );
        const backendBase = positiveFiniteOrNull(pm.base_est_per_month);
        const values = estimateProfileValues(
            estimateProfile,
            pm.monthly_credits_usd,
            providerPricing,
            nativeReq,
            modelId,
            undefined,
            meta.providerId,
            backendBase,
        );
        // A boost segment exists for a stored deal (the backend boost
        // metadata written by that provider's own sync) and for an inferred
        // promo deal; the tokenharbor profile likewise applies its deal
        // uplift only to Token Harbor's own plans (see estimateProfileValues).
        const backendMultiple = positiveFiniteOrNull(pm.boost_multiple);
        const boostMultiple = backendMultiple != null && backendMultiple > 1 ? backendMultiple : null;

        let request = values.request;
        let baseRequest: number | null;
        let dealMultiple: number | null = null;
        // Fallback base for an inferred deal: the stored base, else the
        // request split by the inferred deal multiple.
        const inferredBaseRequest = (total: number | null, multiple: number) =>
            backendBase ?? (total != null ? total / multiple : null);
        if (boostMultiple != null) {
            // The stored deal uplifts the total under every profile. Native
            // stored estimates and the tokenharbor profile (for Token Harbor's
            // own plans) already include the uplift; commandcode/openkodo
            // recomputations do not, so multiply their total by the multiple
            // and keep the segment base at the unboosted recompute.
            const alreadyBoosted =
                estimateProfile === 'native' ||
                (estimateProfile === 'tokenharbor' && meta.providerId === 'tokenharbor') ||
                (estimateProfile === 'opencode' && meta.providerId === 'opencode');
            if (estimateProfile === 'tokenharbor' && meta.providerId === 'tokenharbor') {
                baseRequest = values.baseRequest ?? backendBase;
            } else if (estimateProfile === 'native' && backendBase != null) {
                baseRequest = backendBase;
            } else if (values.request != null) {
                if (alreadyBoosted) {
                    baseRequest = values.request / boostMultiple;
                } else {
                    baseRequest = values.request;
                    request = values.request * boostMultiple;
                }
            } else {
                baseRequest = values.request;
            }
        } else {
            dealMultiple = inferredDealMultiple(nativeReq, backendBase);
            if (dealMultiple == null) {
                request = values.request;
                baseRequest = values.request;
            } else {
                // Effective-priced promo rows already include their discount in
                // pricing, so never multiply the recomputed total again.
                if (
                    estimateProfile === 'native' ||
                    (estimateProfile === 'tokenharbor' && meta.providerId === 'tokenharbor')
                ) {
                    baseRequest = inferredBaseRequest(request, dealMultiple);
                } else if (providerPricing != null) {
                    const listPricing = {
                        input: providerPricing.input * dealMultiple,
                        output: providerPricing.output * dealMultiple,
                        cache_read: providerPricing.cache_read * dealMultiple,
                        cache_write:
                            providerPricing.cache_write != null ? providerPricing.cache_write * dealMultiple : null,
                    };
                    const listValues = estimateProfileValues(
                        estimateProfile,
                        pm.monthly_credits_usd,
                        listPricing,
                        null,
                        modelId,
                        undefined,
                        meta.providerId,
                    );
                    baseRequest = listValues.request ?? inferredBaseRequest(request, dealMultiple);
                } else {
                    baseRequest = inferredBaseRequest(request, dealMultiple);
                }
            }
        }

        return {
            credit: pm.monthly_credits_usd,
            request,
            boostMultiple: boostMultiple ?? dealMultiple,
            baseRequest,
        };
    };

    const fundingOf = (modelId: string): Record<string, PlanFunding> => {
        const out: Record<string, PlanFunding> = {};
        for (const plan of availablePlans) {
            out[plan.planId] = getFunding(plan, modelId);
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

    const pricingByModelAndProvider = groupPricingByModelAndProvider(db.pricing);
    const pricingByModel = buildPricingByModel(pricingByModelAndProvider);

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
            funding: fundingOf(model.id),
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
