import { describe, expect, it } from 'vitest';
import {
    CHART_METRIC_STORAGE_KEY,
    FILTERS_STORAGE_KEY,
    PLAN_SELECTION_STORAGE_KEY,
    readStoredViewState,
    resetViewState,
    resolveViewState,
    writeStoredViewState,
} from './view-state';
import { DEFAULT_INTEL_THRESHOLD, DEFAULT_OLD_BEFORE } from './normalize';
import type { PlanComparisonFilters } from './normalize';
import type { SortOptionId } from './sort';
import type { Plan } from './types';
import type { ChartMetric } from './view-state';
import type { EstimateProfile } from './estimate-profile';

class MemoryStorage {
    private data = new Map<string, string>();
    getItem(key: string): string | null {
        return this.data.get(key) ?? null;
    }
    setItem(key: string, value: string): void {
        this.data.set(key, value);
    }
    removeItem(key: string): void {
        this.data.delete(key);
    }
}

const PLANS: Plan[] = [
    {
        id: 'cmd-go',
        provider_id: 'command-code',
        name: 'Command Code Go',
        monthly_price_usd: 1,
        monthly_credit_usd: 10,
        has_api_access: false,
        limit_monthly_usd: 10,
    },
    {
        id: 'oc-go',
        provider_id: 'opencode',
        name: 'OpenCode Go',
        monthly_price_usd: 10,
        monthly_credit_usd: 60,
        has_api_access: true,
        limit_monthly_usd: 60,
    },
];

const DEFAULTS: {
    filters: PlanComparisonFilters;
    sortOption: SortOptionId;
    chartMetric: ChartMetric;
    estimateProfile: EstimateProfile;
} = {
    filters: {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    },
    sortOption: 'newest',
    chartMetric: 'credit',
    estimateProfile: 'native',
};

describe('resolveViewState', () => {
    it('uses defaults when nothing is stored', () => {
        const state = resolveViewState({ stored: {}, plans: PLANS, defaults: DEFAULTS });

        expect(state.filters).toEqual(DEFAULTS.filters);
        expect(state.sortOption).toBe('newest');
        expect(state.chartMetric).toBe('credit');
        expect(state.planSelection).toEqual({ 'cmd-go': true, 'oc-go': true });
    });

    it('restores valid stored filters, sort, metric, and plan selection', () => {
        const state = resolveViewState({
            stored: {
                filters: {
                    hideOldModels: false,
                    oldBefore: '2024-03-11',
                    hideLowIntel: true,
                    intelThreshold: 40,
                },
                sortOption: 'oldest',
                chartMetric: 'requests',
                planSelection: { 'oc-go': false },
            },
            plans: PLANS,
            defaults: DEFAULTS,
        });

        expect(state.filters).toEqual({
            hideOldModels: false,
            oldBefore: '2024-03-11',
            hideLowIntel: true,
            intelThreshold: 40,
        });
        expect(state.sortOption).toBe('oldest');
        expect(state.chartMetric).toBe('requests');
        // newly available plan falls back to enabled, stored plan is respected
        expect(state.planSelection).toEqual({ 'cmd-go': true, 'oc-go': false });
    });

    it('falls back per field on invalid stored values', () => {
        const state = resolveViewState({
            stored: {
                filters: {
                    hideOldModels: 'yes',
                    oldBefore: '03/11/2024',
                    hideLowIntel: 1,
                    intelThreshold: 'high',
                },
                sortOption: 'cheapest',
                chartMetric: 'tokens',
                planSelection: { 'oc-go': 'nope' },
            } as never,
            plans: PLANS,
            defaults: DEFAULTS,
        });

        expect(state.filters).toEqual(DEFAULTS.filters);
        expect(state.sortOption).toBe('newest');
        expect(state.chartMetric).toBe('credit');
        expect(state.planSelection).toEqual({ 'cmd-go': true, 'oc-go': true });
    });

    it('partially restores valid fields when siblings are invalid', () => {
        const state = resolveViewState({
            stored: {
                filters: { hideLowIntel: true },
                sortOption: 'not-a-sort',
                chartMetric: 'requests',
            } as never,
            plans: PLANS,
            defaults: DEFAULTS,
        });

        expect(state.filters).toEqual({ ...DEFAULTS.filters, hideLowIntel: true });
        expect(state.sortOption).toBe('newest');
        expect(state.chartMetric).toBe('requests');
    });
});

describe('view state storage', () => {
    it('round-trips through storage under separate keys', () => {
        const storage = new MemoryStorage();
        const state = {
            filters: { ...DEFAULTS.filters, oldBefore: '2025-01-02', intelThreshold: 33 },
            sortOption: 'name-asc' as const,
            chartMetric: 'requests' as const,
            estimateProfile: 'native' as const,
            planSelection: { 'cmd-go': false, 'oc-go': true },
        };

        writeStoredViewState(state, storage);

        expect(JSON.parse(storage.getItem(FILTERS_STORAGE_KEY) ?? 'null')).toEqual({
            hideOldModels: state.filters.hideOldModels,
            oldBefore: '2025-01-02',
            hideLowIntel: state.filters.hideLowIntel,
            intelThreshold: 33,
            sortOption: 'name-asc',
        });
        expect(JSON.parse(storage.getItem(PLAN_SELECTION_STORAGE_KEY) ?? 'null')).toEqual(state.planSelection);
        expect(JSON.parse(storage.getItem(CHART_METRIC_STORAGE_KEY) ?? 'null')).toBe('requests');
        expect(readStoredViewState(storage)).toMatchObject({
            filters: {
                hideOldModels: state.filters.hideOldModels,
                oldBefore: '2025-01-02',
                hideLowIntel: state.filters.hideLowIntel,
                intelThreshold: 33,
            },
            sortOption: 'name-asc',
            chartMetric: 'requests',
            planSelection: state.planSelection,
        });
    });

    it('returns empty state for corrupt JSON instead of throwing', () => {
        const storage = new MemoryStorage();
        storage.setItem(FILTERS_STORAGE_KEY, '{not json');

        expect(readStoredViewState(storage)).toEqual({});
    });

    it('resetViewState clears every key', () => {
        const storage = new MemoryStorage();
        writeStoredViewState(
            {
                filters: DEFAULTS.filters,
                sortOption: 'newest',
                chartMetric: 'credit',
                estimateProfile: 'native',
                planSelection: { 'oc-go': false },
            },
            storage,
        );

        resetViewState(storage);

        expect(storage.getItem(FILTERS_STORAGE_KEY)).toBeNull();
        expect(storage.getItem(PLAN_SELECTION_STORAGE_KEY)).toBeNull();
        expect(storage.getItem(CHART_METRIC_STORAGE_KEY)).toBeNull();
    });

    it('round-trips estimateProfile under its own storage key', () => {
        const storage = new MemoryStorage();
        writeStoredViewState(
            {
                filters: DEFAULTS.filters,
                sortOption: 'newest',
                chartMetric: 'credit',
                planSelection: {},
                estimateProfile: 'openkodo',
            },
            storage,
        );
        expect(storage.getItem('pc-estimate-profile')).toBe('"openkodo"');
        const state = resolveViewState({ stored: readStoredViewState(storage), plans: [], defaults: DEFAULTS });
        expect(state.estimateProfile).toBe('openkodo');
    });

    it('falls back to native for invalid stored estimateProfile and after reset', () => {
        const storage = new MemoryStorage();
        storage.setItem('pc-estimate-profile', '"bogus"');
        expect(
            resolveViewState({ stored: readStoredViewState(storage), plans: [], defaults: DEFAULTS }).estimateProfile,
        ).toBe('native');
        resetViewState(storage);
        expect(storage.getItem('pc-estimate-profile')).toBeNull();
    });
});

describe('tokenharbor estimate profile persistence', () => {
    it('accepts tokenharbor as a stored estimateProfile', () => {
        const storage = new MemoryStorage();
        writeStoredViewState(
            {
                filters: DEFAULTS.filters,
                sortOption: 'newest',
                chartMetric: 'credit',
                planSelection: {},
                estimateProfile: 'tokenharbor',
            },
            storage,
        );
        expect(storage.getItem('pc-estimate-profile')).toBe('"tokenharbor"');
        const state = resolveViewState({ stored: readStoredViewState(storage), plans: [], defaults: DEFAULTS });
        expect(state.estimateProfile).toBe('tokenharbor');
    });
});

describe('opencode estimate profile persistence', () => {
    it('accepts opencode as a stored estimateProfile', () => {
        const storage = new MemoryStorage();
        writeStoredViewState(
            {
                filters: DEFAULTS.filters,
                sortOption: 'newest',
                chartMetric: 'credit',
                planSelection: {},
                estimateProfile: 'opencode',
            },
            storage,
        );
        expect(storage.getItem('pc-estimate-profile')).toBe('"opencode"');
        const state = resolveViewState({ stored: readStoredViewState(storage), plans: [], defaults: DEFAULTS });
        expect(state.estimateProfile).toBe('opencode');
    });
});
