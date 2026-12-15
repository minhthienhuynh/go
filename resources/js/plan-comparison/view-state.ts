import { DEFAULT_INTEL_THRESHOLD, DEFAULT_OLD_BEFORE } from './normalize';
import type { PlanComparisonFilters, PlanSelection } from './normalize';
import type { EstimateProfile } from './estimate-profile';
import type { SortOptionId } from './sort';
import type { Plan } from './types';

/** Sort options selectable in the UI; hidden price sorts are not restorable. */
const VISIBLE_SORT_OPTIONS: readonly string[] = [
    'newest',
    'oldest',
    'name-asc',
    'name-desc',
    'context-desc',
    'intelligence-desc',
];

export type ChartMetric = 'credit' | 'requests';

export interface ViewState {
    filters: PlanComparisonFilters;
    sortOption: SortOptionId;
    chartMetric: ChartMetric;
    estimateProfile: EstimateProfile;
    planSelection: PlanSelection;
}

export interface StoredViewState {
    filters?: unknown;
    sortOption?: unknown;
    chartMetric?: unknown;
    estimateProfile?: unknown;
    planSelection?: unknown;
}

export const FILTERS_STORAGE_KEY = 'pc-filters';
export const PLAN_SELECTION_STORAGE_KEY = 'pc-plan-selection';
export const CHART_METRIC_STORAGE_KEY = 'pc-chart-metric';
export const ESTIMATE_PROFILE_STORAGE_KEY = 'pc-estimate-profile';

type StorageLike = {
    getItem(key: string): string | null;
    setItem(key: string, value: string): void;
    removeItem(key: string): void;
};

function defaultStorage(): StorageLike | null {
    try {
        return typeof localStorage !== 'undefined' ? localStorage : null;
    } catch {
        return null;
    }
}

function readJSON(storage: StorageLike | null | undefined, key: string): unknown {
    try {
        const raw = (storage ?? defaultStorage())?.getItem(key);
        return raw == null ? undefined : JSON.parse(raw);
    } catch {
        return undefined;
    }
}

function writeJSON(storage: StorageLike | null | undefined, key: string, value: unknown): void {
    try {
        (storage ?? defaultStorage())?.setItem(key, JSON.stringify(value));
    } catch {
        // Ignore storage write errors in restricted browser contexts.
    }
}

function removeKey(storage: StorageLike | null | undefined, key: string): void {
    try {
        (storage ?? defaultStorage())?.removeItem(key);
    } catch {
        // Ignore storage errors in restricted browser contexts.
    }
}

const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function resolveFilters(stored: unknown, defaults: PlanComparisonFilters): PlanComparisonFilters {
    if (!isRecord(stored)) return { ...defaults };
    return {
        hideOldModels: typeof stored.hideOldModels === 'boolean' ? stored.hideOldModels : defaults.hideOldModels,
        oldBefore:
            typeof stored.oldBefore === 'string' && ISO_DATE_RE.test(stored.oldBefore)
                ? stored.oldBefore
                : defaults.oldBefore,
        hideLowIntel: typeof stored.hideLowIntel === 'boolean' ? stored.hideLowIntel : defaults.hideLowIntel,
        intelThreshold:
            typeof stored.intelThreshold === 'number' && Number.isFinite(stored.intelThreshold)
                ? stored.intelThreshold
                : defaults.intelThreshold,
    };
}

function resolveSortOption(stored: unknown, fallback: SortOptionId): SortOptionId {
    return typeof stored === 'string' && VISIBLE_SORT_OPTIONS.includes(stored) ? (stored as SortOptionId) : fallback;
}

function resolveChartMetric(stored: unknown, fallback: ChartMetric): ChartMetric {
    return stored === 'credit' || stored === 'requests' ? stored : fallback;
}

function resolveEstimateProfile(stored: unknown, fallback: EstimateProfile): EstimateProfile {
    return stored === 'native' ||
        stored === 'opencode' ||
        stored === 'commandcode' ||
        stored === 'openkodo' ||
        stored === 'tokenharbor'
        ? stored
        : fallback;
}

/**
 * Plans that were never toggled (for example one that appears after the
 * visitor last used the page) fall back to enabled, so new plans stay visible.
 */
function resolvePlanSelection(stored: unknown, plans: Plan[]): PlanSelection {
    const record = isRecord(stored) ? stored : {};
    return Object.fromEntries(
        plans.map((plan) => [plan.id, typeof record[plan.id] === 'boolean' ? (record[plan.id] as boolean) : true]),
    );
}

export function resolveViewState(input: {
    stored: StoredViewState;
    plans: Plan[];
    defaults: {
        filters: PlanComparisonFilters;
        sortOption: SortOptionId;
        chartMetric: ChartMetric;
        estimateProfile: EstimateProfile;
    };
}): ViewState {
    const { stored, plans, defaults } = input;
    return {
        filters: resolveFilters(stored.filters, defaults.filters),
        sortOption: resolveSortOption(stored.sortOption, defaults.sortOption),
        chartMetric: resolveChartMetric(stored.chartMetric, defaults.chartMetric),
        estimateProfile: resolveEstimateProfile(stored.estimateProfile, defaults.estimateProfile),
        planSelection: resolvePlanSelection(stored.planSelection, plans),
    };
}

export function readStoredViewState(storage?: StorageLike | null): StoredViewState {
    const state: StoredViewState = {};
    const filters = readJSON(storage, FILTERS_STORAGE_KEY);
    if (filters !== undefined) {
        if (isRecord(filters)) {
            const { sortOption, ...filterFields } = filters;
            state.filters = filterFields;
            if (sortOption !== undefined) state.sortOption = sortOption;
        } else {
            state.filters = filters;
        }
    }
    const planSelection = readJSON(storage, PLAN_SELECTION_STORAGE_KEY);
    if (planSelection !== undefined) state.planSelection = planSelection;
    const chartMetric = readJSON(storage, CHART_METRIC_STORAGE_KEY);
    if (chartMetric !== undefined) state.chartMetric = chartMetric;
    const estimateProfile = readJSON(storage, ESTIMATE_PROFILE_STORAGE_KEY);
    if (estimateProfile !== undefined) state.estimateProfile = estimateProfile;
    return state;
}

export function writeStoredViewState(
    state: {
        filters: PlanComparisonFilters;
        sortOption: SortOptionId;
        chartMetric: ChartMetric;
        estimateProfile: EstimateProfile;
        planSelection: PlanSelection;
    },
    storage?: StorageLike | null,
): void {
    writeJSON(storage, FILTERS_STORAGE_KEY, { ...state.filters, sortOption: state.sortOption });
    writeJSON(storage, PLAN_SELECTION_STORAGE_KEY, state.planSelection);
    writeJSON(storage, CHART_METRIC_STORAGE_KEY, state.chartMetric);
    writeJSON(storage, ESTIMATE_PROFILE_STORAGE_KEY, state.estimateProfile);
}

export function resetViewState(storage?: StorageLike | null): void {
    removeKey(storage, FILTERS_STORAGE_KEY);
    removeKey(storage, PLAN_SELECTION_STORAGE_KEY);
    removeKey(storage, CHART_METRIC_STORAGE_KEY);
    removeKey(storage, ESTIMATE_PROFILE_STORAGE_KEY);
}

const DEFAULT_FILTERS: PlanComparisonFilters = {
    hideOldModels: true,
    oldBefore: DEFAULT_OLD_BEFORE,
    hideLowIntel: false,
    intelThreshold: DEFAULT_INTEL_THRESHOLD,
};

export const DEFAULT_VIEW_DEFAULTS = {
    filters: DEFAULT_FILTERS,
    sortOption: 'newest' as SortOptionId,
    chartMetric: 'credit' as ChartMetric,
    estimateProfile: 'native' as EstimateProfile,
};
