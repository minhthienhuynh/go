import { describe, expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { createChartRuntime } from '@tanstack/charts';
import type { ChartPoint, ChartTooltipContentContext, SceneNode } from '@tanstack/charts';
import { resolveChartPointerFocus } from '@tanstack/charts/cursor/host';
import { focusGroupY } from '@tanstack/charts/focus';
import { renderModelTooltipBody } from './components/PlanComparisonChartSection';
import {
    createCreditBarChartDefinition,
    PlanComparisonCreditBarChart,
} from './components/PlanComparisonCreditBarChart';
import { createRequestDotChartDefinition } from './components/PlanComparisonRequestDotChart';
import {
    buildCreditBarData,
    buildLabelMap,
    buildModelTooltipConfig,
    buildModelTooltipContent,
    buildRequestDotData,
    computeBarChartHeight,
    computeDotChartHeight,
    computeSafeLogDomain,
    formatCompactRequests,
} from './chart-shared';
import { estimateProfileValues } from './estimate-profile';
import { formatUsd } from './format-usd';
import { fundingWithPlans, modelInfoFields, resolveTimeOfDayRates } from './model-info';
import {
    DEFAULT_INTEL_THRESHOLD,
    DEFAULT_OLD_BEFORE,
    defaultPlanSelection,
    modelMapRows,
    normalizePlanComparisonDatabase,
} from './normalize';
import { fetchedLabel, resolveRefreshOutcome } from './refresh';
import { resolvePlanMeta } from './plan-colors';
import { SORT_OPTIONS, sortRows } from './sort';
import { applyThemeToDocument, persistTheme, readStoredTheme, resolveTheme } from './theme';
import { PlanComparisonFilterBar, VISIBLE_SORT_ITEMS } from './components/PlanComparisonFilterBar';
import { PlanComparisonPlanCards } from './components/PlanComparisonPlanCards';
import type { AIModel, DatabasePayload, ModelMapEntry, ModelPricing, SyncResult } from './types';

function sampleDatabase(): DatabasePayload {
    return {
        providers: [{ id: 'opencode', name: 'OpenCode Go' }],
        plans: [
            {
                id: 'oc-go',
                provider_id: 'opencode',
                name: 'OpenCode Go',
                monthly_price_usd: 10,
                monthly_credit_usd: 60,
                has_api_access: true,
                limit_5h_usd: 12,
                limit_weekly_usd: 30,
                limit_monthly_usd: 60,
                limit_5h_percent: 20,
                limit_weekly_percent: 50,
                limit_monthly_percent: 100,
            },
        ],
        models: [
            {
                id: 'glm-5.2',
                name: 'GLM-5.2',
                context_window: 200_000,
                output_limit: 64_000,
                supports_text: true,
                supports_vision: false,
                supports_reasoning: true,
                intelligence_index: 30,
                release_date: '2026-09-02',
            },
            {
                id: 'glm-5.10',
                name: 'GLM-5.10',
                context_window: 200_000,
                output_limit: 64_000,
                supports_text: true,
                supports_vision: true,
                supports_reasoning: true,
                intelligence_index: 23,
                release_date: '2026-10-01',
            },
            {
                id: 'old-model',
                name: 'Old Model',
                supports_text: true,
                supports_vision: false,
                supports_reasoning: false,
                intelligence_index: 40,
                release_date: '2026-08-31',
            },
            {
                id: 'zero-req',
                name: 'Zero Req Model',
                supports_text: true,
                supports_vision: false,
                supports_reasoning: false,
                intelligence_index: 24,
                release_date: '2026-09-15',
            },
            {
                id: 'unfunded',
                name: 'Unfunded Model',
                supports_text: true,
                supports_vision: false,
                supports_reasoning: false,
                intelligence_index: 28,
                release_date: '2026-09-20',
            },
        ],
        pricing: [
            {
                provider_id: 'opencode',
                model_id: 'glm-5.2',
                tier: 'peak',
                peak_schedule: 'Mon-Fri 01:00-04:00 UTC',
                input: 2.0,
                output: 6.0,
                cache_read: 0.4,
                cache_write: null,
            },
            {
                provider_id: 'opencode',
                model_id: 'glm-5.2',
                tier: 'standard',
                input: 1.0,
                output: 3.0,
                cache_read: 0.003,
                cache_write: 0.5,
            },
            {
                provider_id: 'opencode',
                model_id: 'glm-5.10',
                tier: 'standard',
                input: 0.2,
                output: 0.8,
                cache_read: 0.05,
                cache_write: null,
            },
        ],
        plan_models: [
            {
                plan_id: 'oc-go',
                model_id: 'glm-5.2',
                monthly_credits_usd: 10,
                est_per_5h: 100,
                est_per_week: 300,
                est_per_month: 600,
            },
            {
                plan_id: 'oc-go',
                model_id: 'glm-5.10',
                monthly_credits_usd: 200,
                est_per_5h: 500,
                est_per_week: 1500,
                est_per_month: 3000,
            },
            {
                plan_id: 'oc-go',
                model_id: 'zero-req',
                monthly_credits_usd: 60,
                est_per_5h: 0,
                est_per_week: 0,
                est_per_month: 0,
            },
        ],
    };
}

function promoDealDb(): DatabasePayload {
    return {
        providers: [{ id: 'tokenharbor', name: 'Token Harbor' }],
        plans: [
            {
                id: 'th-agent',
                provider_id: 'tokenharbor',
                name: 'Agent Pass',
                monthly_price_usd: 1.99,
                monthly_credit_usd: 10,
                has_api_access: true,
                limit_monthly_usd: 10,
            },
        ],
        models: [
            {
                id: 'deepseek-v4.1-flash-1214',
                name: 'DeepSeek V4.1 Flash 1214',
                supports_text: true,
                supports_vision: false,
                supports_reasoning: true,
                intelligence_index: 30,
                release_date: '2026-10-01',
            },
            {
                id: 'deepseek-v4.1-flash-1017',
                name: 'DeepSeek V4.1 Flash 1017',
                supports_text: true,
                supports_vision: false,
                supports_reasoning: true,
                intelligence_index: 30,
                release_date: '2026-10-01',
            },
        ],
        pricing: [
            {
                provider_id: 'tokenharbor',
                model_id: 'deepseek-v4.1-flash-1214',
                tier: 'standard',
                input: 0.15,
                output: 0.6,
                cache_read: 0.003,
            },
            {
                provider_id: 'tokenharbor',
                model_id: 'deepseek-v4.1-flash-1214',
                tier: 'off_peak',
                input: 0.075,
                output: 0.3,
                cache_read: 0.0015,
            },
            {
                provider_id: 'tokenharbor',
                model_id: 'deepseek-v4.1-flash-1017',
                tier: 'standard',
                input: 0.3,
                output: 1.2,
                cache_read: 0.006,
            },
            {
                provider_id: 'tokenharbor',
                model_id: 'deepseek-v4.1-flash-1017',
                tier: 'off_peak',
                input: 0.15,
                output: 0.6,
                cache_read: 0.003,
            },
        ],
        plan_models: [
            {
                plan_id: 'th-agent',
                model_id: 'deepseek-v4.1-flash-1214',
                monthly_credits_usd: 10,
                est_per_month: 10822,
                est_per_week: 2705,
                base_est_per_month: 5411,
            },
            {
                plan_id: 'th-agent',
                model_id: 'deepseek-v4.1-flash-1017',
                monthly_credits_usd: 10,
                est_per_month: 5411,
                est_per_week: 1352,
            },
        ],
    };
}

function vercelTokenPassDb(): DatabasePayload {
    const models: Array<[string, string, number, number, number]> = [
        ['kimi-k3', 'Kimi K3', 3.0, 15.0, 0.3],
        ['kimi-k3.1-pro', 'Kimi K3.1 Pro', 2.0, 10.0, 0.2],
        ['glm-5.3', 'GLM 5.3', 1.4, 4.4, 0.26],
        ['glm-5.3-flash', 'GLM 5.3 Flash', 0.15, 0.5, 0.03],
        ['deepseek-v4.1-flash', 'DeepSeek V4.1 Flash', 0.15, 0.6, 0.003],
        ['deepseek-v4.1-flash-1017', 'DeepSeek V4.1 Flash 1017', 0.15, 0.6, 0.003],
        ['deepseek-v4.1-flash-1214', 'DeepSeek V4.1 Flash 1214', 0.15, 0.6, 0.003],
        ['ergo-1.0', 'Amazon Ergo 1.0', 1.0, 3.0, 0.03],
    ];
    const credits: Record<string, number> = {
        'kimi-k3': 25,
        'kimi-k3.1-pro': 25,
        'glm-5.3': 100,
        'glm-5.3-flash': 25,
        'deepseek-v4.1-flash': 50,
        'deepseek-v4.1-flash-1017': 50,
        'deepseek-v4.1-flash-1214': 50,
        'ergo-1.0': 25,
    };
    return {
        providers: [{ id: 'vercel', name: 'Vercel' }],
        plans: [
            {
                id: 'vc-pass',
                provider_id: 'vercel',
                name: 'Vercel Token Pass',
                monthly_price_usd: 5,
                monthly_credit_usd: 100,
                has_api_access: true,
                limit_5h_percent: 20,
                limit_monthly_usd: 100,
                limit_monthly_percent: 100,
            },
        ],
        models: models.map(([id, name]) => ({
            id,
            name,
            supports_text: true,
            supports_vision: false,
            supports_reasoning: true,
            intelligence_index: 30,
            release_date: '2026-10-01',
        })),
        pricing: models.map(([id, , input, output, cacheRead]) => ({
            provider_id: 'vercel',
            model_id: id,
            tier: 'standard',
            input,
            output,
            cache_read: cacheRead,
        })),
        plan_models: models.map(([id]) => ({
            plan_id: 'vc-pass',
            model_id: id,
            monthly_credits_usd: credits[id]!,
        })),
    };
}

function openDesignGoDb(): DatabasePayload {
    const models: Array<[string, string, number, number, number]> = [
        ['deepseek-v4-pro', 'DeepSeek V4 Pro', 0.264, 0.792, 0.0088],
        ['kimi-k2.7-code', 'Kimi K2.7 Code', 0.9025, 3.8, 0.1805],
        ['hy4-flash', 'Hunyuan 4 Flash', 0.0665, 0.26695, 0.00285],
        ['hy4-preview', 'Hy4 Preview', 0.7923, 2.37595, 0.0399],
        ['claude-haiku-5.5', 'Claude Haiku 5.5', 0.095, 0.475, 0.0095],
        ['mimo-v2.6-pro', 'MiMo V2.6 Pro', 0.435, 0.87, 0.0036],
        ['gpt-6-luna', 'GPT-6 Luna', 0.095, 0.475, 0.0095],
        ['minimax-m4', 'MiniMax M4', 0.8, 3.1, 0.05],
        ['minimax-m3.1-flash', 'MiniMax M3.1 Flash', 0.1425, 0.57, 0.01425],
        ['glm-5.3-flash', 'GLM-5.3 Flash', 0.075, 0.25, 0.015],
        ['deepseek-v4-flash-vision-exp', 'DeepSeek V4 Flash Vision Exp', 0.176, 0.528, 0.0056],
        ['mimo-v2.6-flash', 'MiMo V2.6 Flash', 0.14, 0.28, 0.0028],
        ['deepseek-v4-flash', 'DeepSeek V4 Flash', 0.176, 0.528, 0.0056],
        ['kimi-k3.2-flash', 'Kimi K3.2 Flash', 0.3, 1.2, 0.006],
        ['deepseek-v4.1-flash-1214', 'DeepSeek V4.1 Flash 1214', 0.06, 0.24, 0.0012],
        ['deepseek-v4.1-flash-economy', 'DeepSeek V4.1 Flash Eco', 0.105, 0.42, 0.0021],
    ];
    const credits: Record<string, number> = {
        'deepseek-v4-pro': 60,
        'kimi-k2.7-code': 60,
        'hy4-flash': 60,
        'hy4-preview': 60,
        'claude-haiku-5.5': 15,
        'mimo-v2.6-pro': 15,
        'gpt-6-luna': 15,
        'minimax-m4': 60,
        'minimax-m3.1-flash': 60,
        'glm-5.3-flash': 60,
        'deepseek-v4-flash-vision-exp': 60,
        'mimo-v2.6-flash': 15,
        'deepseek-v4-flash': 60,
        'kimi-k3.2-flash': 80,
        'deepseek-v4.1-flash-1214': 140,
        'deepseek-v4.1-flash-economy': 220,
    };
    return {
        providers: [{ id: 'opendesign', name: 'OpenDesign' }],
        plans: [
            {
                id: 'od-go',
                provider_id: 'opendesign',
                name: 'OpenDesign Go',
                monthly_price_usd: 10,
                monthly_credit_usd: 220,
                has_api_access: true,
                limit_5h_usd: 18,
                limit_weekly_usd: 55,
                limit_monthly_usd: 220,
                limit_5h_percent: 8.18,
                limit_weekly_percent: 25,
                limit_monthly_percent: 100,
            },
        ],
        models: models.map(([id, name]) => ({
            id,
            name,
            supports_text: true,
            supports_vision: false,
            supports_reasoning: true,
            intelligence_index: 30,
            release_date: '2026-10-01',
        })),
        pricing: models.map(([id, , input, output, cacheRead]) => ({
            provider_id: 'opendesign',
            model_id: id,
            tier: 'standard',
            input,
            output,
            cache_read: cacheRead,
        })),
        plan_models: models.map(([id]) => ({
            plan_id: 'od-go',
            model_id: id,
            monthly_credits_usd: credits[id]!,
        })),
    };
}

function openKodoGoDb(): DatabasePayload {
    const models: Array<[string, string, number, number, boolean, number]> = [
        ['muse-ember-1.1', 'Muse Ember 1.1', 1_048_576, 524_288, true, 20],
        ['deepseek-v4.1-flash-1017', 'DeepSeek V4.1 Flash 1017', 1_000_000, 393_216, true, 120],
        ['deepseek-v4.1-flash-1214', 'DeepSeek V4.1 Flash 1214', 1_000_000, 393_216, true, 120],
        ['deepseek-v4.1-flash-economy', 'DeepSeek V4.1 Flash Eco', 1_000_000, 393_216, true, 20],
        ['claude-haiku-5.5', 'Claude Haiku 5.5', 1_000_000, 64_000, true, 25],
        ['deepseek-v4.1-flash-economy-1214', 'DeepSeek V4.1 Flash Economy 1214', 1_000_000, 393_216, true, 40],
        ['deepseek-v4-pro', 'DeepSeek V4 Pro 0813', 1_000_000, 131_072, false, 15],
        ['glm-5.3', 'GLM-5.3', 1_000_000, 131_072, true, 75],
        ['minimax-m4', 'MiniMax M4', 1_000_000, 131_072, true, 40],
        ['glm-5.3-flash', 'GLM-5.3 Flash', 1_000_000, 131_072, true, 90],
        ['hy4-flash', 'Hunyuan 4 Flash', 1_000_000, 131_072, true, 10],
        ['hy4', 'Hunyuan 4', 1_000_000, 65_536, false, 10],
        ['hy4.1-flash', 'Hunyuan 4.1 Flash', 1_000_000, 64_000, true, 10],
        ['gpt-6-luna', 'GPT 6 Luna', 1_050_000, 128_000, true, 25],
    ];
    const standardPricing: Array<[string, number, number, number, number | null]> = [
        ['muse-ember-1.1', 0.056, 0.28, 0.0016, null],
        ['deepseek-v4.1-flash-1017', 0.15, 0.6, 0.003, null],
        ['deepseek-v4.1-flash-1214', 0.15, 0.6, 0.003, null],
        ['deepseek-v4.1-flash-economy', 0.15, 0.6, 0.003, null],
        ['claude-haiku-5.5', 0.1, 0.5, 0.01, 0.125],
        ['deepseek-v4.1-flash-economy-1214', 0.12, 0.48, 0.002, null],
        ['deepseek-v4-pro', 0.66, 1.98, 0.022, null],
        ['glm-5.3', 1.4, 4.4, 0.26, null],
        ['minimax-m4', 0.8, 3.1, 0.05, null],
        ['glm-5.3-flash', 0.15, 0.5, 0.03, null],
        ['hy4-flash', 0.07, 0.281, 0.003, null],
        ['hy4', 0.834, 2.501, 0.042, null],
        ['hy4.1-flash', 0.07, 0.28, 0.003, null],
        ['gpt-6-luna', 0.1, 0.5, 0.01, 0.125],
    ];
    const peakPricing: Array<[string, number, number, number]> = [
        ['deepseek-v4.1-flash-1017', 0.3, 1.2, 0.006],
        ['deepseek-v4.1-flash-1214', 0.3, 1.2, 0.006],
        ['deepseek-v4.1-flash-economy', 0.3, 1.2, 0.006],
        ['deepseek-v4.1-flash-economy-1214', 0.24, 0.96, 0.005],
        ['deepseek-v4-pro', 1.32, 3.96, 0.044],
    ];
    const peakSchedule = 'Mon–Fri 01:00–04:00 & 06:00–10:00 UTC; CN holidays off-peak';
    const peakWindows = [
        { days: [1, 2, 3, 4, 5], start_minute_utc: 60, end_minute_utc: 240 },
        { days: [1, 2, 3, 4, 5], start_minute_utc: 360, end_minute_utc: 600 },
    ];
    return {
        providers: [{ id: 'openkodo', name: 'OpenKodo' }],
        plans: [
            {
                id: 'ok-go',
                provider_id: 'openkodo',
                name: 'Go',
                monthly_price_usd: 9.9,
                monthly_credit_usd: 120,
                has_api_access: true,
                limit_5h_usd: 18,
                limit_weekly_usd: 36,
                limit_monthly_usd: 120,
                limit_5h_percent: 15,
                limit_weekly_percent: 30,
                limit_monthly_percent: 100,
            },
        ],
        models: models.map(([id, name, contextWindow, outputLimit, vision]) => ({
            id,
            name,
            context_window: contextWindow,
            output_limit: outputLimit,
            supports_text: true,
            supports_vision: vision,
            supports_reasoning: true,
            intelligence_index: 30,
            release_date: '2026-10-01',
        })),
        pricing: [
            ...standardPricing.map(([id, input, output, cacheRead, cacheWrite]) => ({
                provider_id: 'openkodo',
                model_id: id,
                tier: 'standard',
                input,
                output,
                cache_read: cacheRead,
                cache_write: cacheWrite,
            })),
            ...peakPricing.map(([id, input, output, cacheRead]) => ({
                provider_id: 'openkodo',
                model_id: id,
                tier: 'peak',
                peak_schedule: peakSchedule,
                peak_windows: peakWindows,
                input,
                output,
                cache_read: cacheRead,
                cache_write: null,
            })),
        ],
        plan_models: models.map(([id, , , , , credit]) => ({
            plan_id: 'ok-go',
            model_id: id,
            monthly_credits_usd: credit,
        })),
    };
}

describe('defaults & formatters', () => {
    it('uses the spec cutoff defaults', () => {
        expect(DEFAULT_OLD_BEFORE).toBe('2026-09-02');
        expect(DEFAULT_INTEL_THRESHOLD).toBe(24);
    });

    it('formats USD cleanly', () => {
        expect(formatUsd(10)).toBe('$10');
        expect(formatUsd(2.5)).toBe('$2.50');
        expect(formatUsd(1200)).toBe('$1,200');
    });
});

describe('normalizePlanComparisonDatabase', () => {
    it('ANDs the text search after the other filters', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
            searchQuery: 'glm',
        });
        // old-model is hidden by the date filter even though it does not match "glm".
        expect(normalized.creditRows.map((row) => row.model.id)).toEqual(['glm-5.2', 'glm-5.10']);

        const narrowed = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
            searchQuery: 'glm 5.10',
        });
        expect(narrowed.creditRows.map((row) => row.model.id)).toEqual(['glm-5.10']);
    });

    it('returns no rows and empty footers when the search matches nothing', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
            searchQuery: 'zzzz-no-such-model',
        });
        expect(normalized.creditRows).toEqual([]);
        expect(normalized.dotRows).toEqual([]);
        expect(normalized.skippedModelNames).toEqual([]);
        expect(normalized.noRequestModelNames).toEqual([]);
    });

    it('computes plan cards, filters old models, and excludes non-positive est_per_month from dotRows', () => {
        const db = sampleDatabase();
        const selection = defaultPlanSelection(db.plans);
        const normalized = normalizePlanComparisonDatabase(
            db,
            {
                hideOldModels: true,
                oldBefore: DEFAULT_OLD_BEFORE,
                hideLowIntel: false,
                intelThreshold: DEFAULT_INTEL_THRESHOLD,
            },
            selection,
        );

        expect(normalized.planCards).toHaveLength(1);
        const card = normalized.planCards[0]!;
        expect(card.limitPercent).toEqual({ '5h': 20, weekly: 50, monthly: 100 });
        expect(card.creditRange).toEqual({ min: 10, max: 200 });
        expect(card.modelCount).toBe(3);

        // old-model (2026-08-31) is filtered out; glm-5.2 (2026-09-02) is kept
        expect(normalized.creditRows.map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10', 'zero-req']);
        // zero-req has est_per_month === 0, so it must NOT be in dotRows (scaleLog safety)
        expect(normalized.dotRows.map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10']);
        expect(normalized.noRequestModelNames).toEqual(['Zero Req Model']);
        expect(normalized.skippedModelNames).toEqual(['Unfunded Model']);
    });

    it('keeps a single-value credit range when all model credits are uniform', () => {
        const db = sampleDatabase();
        for (const row of db.plan_models) row.monthly_credits_usd = 10;
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        expect(normalized.planCards[0]?.creditRange).toEqual({ min: 10, max: 10 });

        const html = renderToStaticMarkup(
            createElement(PlanComparisonPlanCards, {
                planCards: normalized.planCards,
                selection: {},
                onToggle: () => {},
            }),
        );
        expect(html).toContain('$10');
        expect(html).not.toContain('$10–$10');
    });

    it('derives limitPercent from USD limits when explicit percents are missing', () => {
        const db = sampleDatabase();
        db.plans[0] = {
            id: 'oc-go',
            provider_id: 'opencode',
            name: 'OpenCode Go',
            monthly_price_usd: 10,
            monthly_credit_usd: 60,
            has_api_access: true,
            limit_5h_usd: 12,
            limit_weekly_usd: 30,
            limit_monthly_usd: 60,
        };
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: false,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        expect(normalized.planCards[0]?.limitPercent).toEqual({ '5h': 20, weekly: 50, monthly: 100 });
    });

    it('filters low-intelligence models when hideLowIntel is enabled', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: true,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        // glm-5.10 has 23 (< 24) so it is hidden; zero-req has 24 (>= 24) so it is kept
        expect(normalized.creditRows.map((r) => r.model.id)).toEqual(['glm-5.2', 'zero-req']);
    });

    it('disambiguates duplicate model names with canonical IDs in chart labels', () => {
        const db = sampleDatabase();
        db.models = [
            { ...db.models[0]!, id: 'deepseek-v4.1-flash-economy', name: 'DeepSeek V4.1 Flash Eco' },
            { ...db.models[0]!, id: 'deepseek-v4.1-flash-eco', name: 'DeepSeek V4.1 Flash Eco' },
        ];
        db.plan_models = [
            { plan_id: 'oc-go', model_id: 'deepseek-v4.1-flash-economy', monthly_credits_usd: 20 },
            { plan_id: 'oc-go', model_id: 'deepseek-v4.1-flash-eco', monthly_credits_usd: 40 },
        ];

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });

        const labels = normalized.creditRows.map((row) => row.label);
        expect(labels).toEqual([
            'DeepSeek V4.1 Flash Eco (deepseek-v4.1-flash-economy)',
            'DeepSeek V4.1 Flash Eco (deepseek-v4.1-flash-eco)',
        ]);
        expect(new Set(labels).size).toBe(2);
        expect(normalized.noRequestModelNames).toEqual(labels);
        expect([...buildLabelMap(normalized.creditRows).values()]).toEqual(labels);
    });

    it('sorts plan cards by provider name and then monthly price', () => {
        const db = sampleDatabase();
        db.providers = [
            { id: 'vercel', name: 'Vercel' },
            { id: 'opencode', name: 'OpenCode Go' },
            { id: 'command-code', name: 'Command Code' },
            { id: 'openkodo', name: 'OpenKodo' },
        ];
        db.plans = [
            {
                id: 'vc-pass',
                provider_id: 'vercel',
                name: 'Vercel Token Pass',
                monthly_price_usd: 5,
                monthly_credit_usd: 100,
                has_api_access: true,
                limit_monthly_usd: 100,
            },
            {
                id: 'ok-go',
                provider_id: 'openkodo',
                name: 'Go',
                monthly_price_usd: 9.9,
                monthly_credit_usd: 120,
                has_api_access: true,
                limit_monthly_usd: 120,
            },
            {
                id: 'ok-lite',
                provider_id: 'openkodo',
                name: 'Lite',
                monthly_price_usd: 4.99,
                monthly_credit_usd: 40,
                has_api_access: true,
                limit_monthly_usd: 40,
            },
            {
                id: 'cmd-go',
                provider_id: 'command-code',
                name: 'Go Plan',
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

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });

        expect(normalized.planCards.map((card) => card.id)).toEqual(['cmd-go', 'oc-go', 'ok-lite', 'ok-go', 'vc-pass']);
    });

    it('pairs standard and peak pricing from the same provider and computes 2-plan cards cleanly', () => {
        const db = sampleDatabase();
        db.providers.push({ id: 'command-code', name: 'Command Code' });
        db.plans.push({
            id: 'cmd-go',
            provider_id: 'command-code',
            name: 'Go Plan',
            monthly_price_usd: 1,
            monthly_credit_usd: 10,
            has_api_access: false,
            limit_5h_usd: 3,
            limit_weekly_usd: 6,
            limit_monthly_usd: 10,
            limit_5h_percent: 30,
            limit_weekly_percent: 60,
            limit_monthly_percent: 100,
        });
        // Model 'glm-5.10' only had opencode standard in sampleDatabase; insert command-code standard FIRST + peak
        // so cross-provider naive overwrite would corrupt pairing, plus command-code-only model test on glm-5.2
        db.pricing = [
            {
                provider_id: 'command-code',
                model_id: 'glm-5.10',
                tier: 'standard',
                input: 9.9,
                output: 19.9,
                cache_read: 1.0,
                cache_write: null,
            },
            {
                provider_id: 'command-code',
                model_id: 'glm-5.10',
                tier: 'peak',
                peak_schedule: 'CC Peak',
                input: 12.0,
                output: 24.0,
                cache_read: 1.5,
                cache_write: null,
            },
            {
                provider_id: 'opencode',
                model_id: 'glm-5.10',
                tier: 'standard',
                input: 0.2,
                output: 0.8,
                cache_read: 0.05,
                cache_write: null,
            },
            ...db.pricing.filter((p) => p.model_id !== 'glm-5.10'),
        ];
        db.plan_models.push(
            {
                plan_id: 'cmd-go',
                model_id: 'glm-5.2',
                monthly_credits_usd: 10,
                est_per_month: 900,
            },
            {
                plan_id: 'cmd-go',
                model_id: 'glm-5.10',
                monthly_credits_usd: 6,
                est_per_month: 2400,
            },
        );

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        expect(normalized.planCards).toHaveLength(2);
        const cmdCard = normalized.planCards.find((c) => c.id === 'cmd-go');
        expect(cmdCard?.limitPercent).toEqual({ '5h': 30, weekly: 60, monthly: 100 });
        expect(cmdCard?.creditRange).toEqual({ min: 6, max: 10 });

        // opencode has standard only for glm-5.10 -> must NOT pair opencode standard with command-code peak!
        const glm510 = normalized.creditRows.find((r) => r.model.id === 'glm-5.10')!;
        expect(glm510.pricing?.provider_id).toBe('opencode');
        expect(glm510.pricing?.input).toBe(0.2);
        expect(glm510.peakPricing).toBeNull();
    });

    it('exposes per-provider pricing pairs on each row', () => {
        const normalized = normalizePlanComparisonDatabase(sampleDatabase(), {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        expect(row.pricingByProvider['opencode']?.standard?.input).toBe(1);
        expect(row.pricingByProvider['opencode']?.peak?.input).toBe(2);
        expect(row.pricingByProvider['command-code']).toBeUndefined();
    });

    it('keeps off_peak rows and resolves Token Harbor standard-as-peak pricing', () => {
        const db = sampleDatabase();
        db.pricing.push({
            provider_id: 'tokenharbor',
            model_id: 'glm-5.2',
            tier: 'off_peak',
            peak_schedule: '14:00–00:00 UTC',
            input: 0.075,
            output: 0.3,
            cache_read: 0.0015,
            cache_write: null,
        });
        db.pricing.push({
            provider_id: 'tokenharbor',
            model_id: 'glm-5.2',
            tier: 'standard',
            peak_schedule: 'Daily 00:00–14:00 UTC',
            peak_windows: [{ days: [1, 2, 3, 4, 5, 6, 7], start_minute_utc: 0, end_minute_utc: 840 }],
            input: 0.15,
            output: 0.6,
            cache_read: 0.003,
            cache_write: null,
        });

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const pair = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!.pricingByProvider.tokenharbor;

        expect(pair.offPeak?.input).toBe(0.075);
        const rates = resolveTimeOfDayRates(pair);
        expect(rates?.peak.input).toBe(0.15);
        expect(rates?.offPeak?.input).toBe(0.075);
        expect(rates?.windows).toHaveLength(1);
        expect(rates?.peakSchedule).toBe('Daily 00:00–14:00 UTC');
    });
});

describe('estimate profile recompute', () => {
    const profileDb: DatabasePayload = {
        providers: [
            { id: 'opencode', name: 'OpenCode Go' },
            { id: 'command-code', name: 'Command Code' },
            { id: 'openkodo', name: 'OpenKodo' },
        ],
        plans: [
            {
                id: 'oc-go',
                provider_id: 'opencode',
                name: 'OpenCode Go',
                monthly_price_usd: 10,
                monthly_credit_usd: 60,
                has_api_access: true,
                limit_monthly_usd: 60,
            },
            {
                id: 'cmd-go',
                provider_id: 'command-code',
                name: 'Go Plan',
                monthly_price_usd: 1,
                monthly_credit_usd: 10,
                has_api_access: false,
                limit_monthly_usd: 10,
            },
            {
                id: 'ok-lite',
                provider_id: 'openkodo',
                name: 'Lite',
                monthly_price_usd: 4.99,
                monthly_credit_usd: 40,
                has_api_access: true,
                limit_monthly_usd: 40,
            },
        ],
        models: [
            {
                id: 'qwen3.7-plus',
                name: 'Qwen3.7 Plus',
                context_window: 1_000_000,
                supports_text: true,
                supports_vision: false,
                supports_reasoning: true,
                intelligence_index: 30,
                release_date: '2026-10-01',
            },
            {
                id: 'deepseek-v4.1-flash',
                name: 'DeepSeek V4.1 Flash 1017',
                context_window: 1_000_000,
                supports_text: true,
                supports_vision: true,
                supports_reasoning: true,
                intelligence_index: 32,
                release_date: '2026-10-01',
            },
        ],
        pricing: [
            {
                provider_id: 'opencode',
                model_id: 'qwen3.7-plus',
                tier: 'standard',
                input: 0.1,
                output: 0.3,
                cache_read: 0.04,
            },
            {
                provider_id: 'command-code',
                model_id: 'qwen3.7-plus',
                tier: 'standard',
                input: 0.1,
                output: 0.3,
                cache_read: 0.08,
            },
            {
                provider_id: 'opencode',
                model_id: 'deepseek-v4.1-flash',
                tier: 'standard',
                input: 0.15,
                output: 0.6,
                cache_read: 0.006,
            },
            {
                provider_id: 'openkodo',
                model_id: 'deepseek-v4.1-flash',
                tier: 'standard',
                input: 0.15,
                output: 0.6,
                cache_read: 0.003,
            },
        ],
        plan_models: [
            { plan_id: 'oc-go', model_id: 'qwen3.7-plus', monthly_credits_usd: 10, est_per_month: 1111 },
            { plan_id: 'cmd-go', model_id: 'qwen3.7-plus', monthly_credits_usd: 10, est_per_month: 2222 },
            { plan_id: 'ok-lite', model_id: 'qwen3.7-plus', monthly_credits_usd: 10, est_per_month: 9999 },
            { plan_id: 'oc-go', model_id: 'deepseek-v4.1-flash', monthly_credits_usd: 40, est_per_month: 5555 },
            { plan_id: 'ok-lite', model_id: 'deepseek-v4.1-flash', monthly_credits_usd: 40, est_per_month: 19000 },
        ],
    };
    const profileFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };
    const fundingOf = (db: DatabasePayload, profile?: 'native' | 'commandcode' | 'openkodo') => {
        const normalized = normalizePlanComparisonDatabase(db, profileFilters, undefined, profile);
        const row = (modelId: string) => normalized.creditRows.find((r) => r.model.id === modelId)!;
        return { qwen: row('qwen3.7-plus'), deepseek: row('deepseek-v4.1-flash') };
    };

    it('defaults to native stored estimates without a profile argument', () => {
        const { qwen, deepseek } = fundingOf(profileDb);
        expect(qwen.funding['oc-go'].request).toBe(1111);
        expect(qwen.funding['cmd-go'].request).toBe(2222);
        expect(deepseek.funding['ok-lite'].request).toBe(19000);
    });

    it('recomputes per-plan requests under commandcode using each plan provider pricing', () => {
        const { qwen } = fundingOf(profileDb, 'commandcode');
        expect(qwen.funding['oc-go'].request).toBe(4670);
        // command-code plans anchor on the stored native estimate (backend
        // used per-row table shapes the frontend cannot recompute).
        expect(qwen.funding['cmd-go'].request).toBe(2222);
        expect(qwen.funding['oc-go'].credit).toBe(10);
        expect(qwen.funding['cmd-go'].credit).toBe(10);
    });

    it('recomputes under openkodo with the script micros pipeline per provider pricing', () => {
        const { deepseek } = fundingOf(profileDb, 'openkodo');
        expect(deepseek.funding['ok-lite'].request).toBe(19000);
        expect(deepseek.funding['oc-go'].request).toBe(17000);
        expect(deepseek.funding['ok-lite'].credit).toBe(40);
    });

    it('uses the tier equivalent to the profile base when switching profiles', () => {
        // TH standard is its peak price; OC/CC/OK standard is off-peak/base.
        // Cross-profile recompute must pick the equivalent tier from the
        // plan's provider: off-peak for OC/CC/OK profiles, peak for TH.
        const tierDb: DatabasePayload = {
            providers: [
                { id: 'tokenharbor', name: 'Token Harbor' },
                { id: 'command-code', name: 'Command Code' },
            ],
            plans: [
                {
                    id: 'th-agent',
                    provider_id: 'tokenharbor',
                    name: 'Agent Pass',
                    monthly_price_usd: 1.99,
                    monthly_credit_usd: 10,
                    has_api_access: true,
                    limit_monthly_usd: 10,
                },
                {
                    id: 'cmd-go',
                    provider_id: 'command-code',
                    name: 'Go Plan',
                    monthly_price_usd: 1,
                    monthly_credit_usd: 10,
                    has_api_access: false,
                    limit_monthly_usd: 10,
                },
            ],
            models: [
                {
                    id: 'deepseek-v4.1-flash-1214',
                    name: 'DeepSeek V4.1 Flash 1214',
                    supports_text: true,
                    supports_vision: false,
                    supports_reasoning: true,
                    intelligence_index: 30,
                    release_date: '2026-10-01',
                },
            ],
            pricing: [
                {
                    provider_id: 'tokenharbor',
                    model_id: 'deepseek-v4.1-flash-1214',
                    tier: 'standard',
                    input: 0.15,
                    output: 0.6,
                    cache_read: 0.003,
                },
                {
                    provider_id: 'tokenharbor',
                    model_id: 'deepseek-v4.1-flash-1214',
                    tier: 'off_peak',
                    input: 0.075,
                    output: 0.3,
                    cache_read: 0.0015,
                },
                {
                    provider_id: 'command-code',
                    model_id: 'deepseek-v4.1-flash-1214',
                    tier: 'standard',
                    input: 0.15,
                    output: 0.6,
                    cache_read: 0.003,
                },
                {
                    provider_id: 'command-code',
                    model_id: 'deepseek-v4.1-flash-1214',
                    tier: 'peak',
                    input: 0.3,
                    output: 1.2,
                    cache_read: 0.006,
                },
            ],
            plan_models: [
                {
                    plan_id: 'th-agent',
                    model_id: 'deepseek-v4.1-flash-1214',
                    monthly_credits_usd: 10,
                    est_per_month: 2222,
                },
                {
                    plan_id: 'cmd-go',
                    model_id: 'deepseek-v4.1-flash-1214',
                    monthly_credits_usd: 10,
                    est_per_month: 1111,
                },
            ],
        };
        const rowOf = (profile: 'opencode' | 'commandcode' | 'openkodo' | 'tokenharbor') =>
            normalizePlanComparisonDatabase(tierDb, profileFilters, undefined, profile).creditRows.find(
                (r) => r.model.id === 'deepseek-v4.1-flash-1214',
            )!;

        // CC profile (base = off-peak): TH uses its off_peak row -> 51300;
        // cmd-go anchors native.
        expect(rowOf('commandcode').funding['th-agent'].request).toBe(51300);
        expect(rowOf('commandcode').funding['cmd-go'].request).toBe(1111);
        // OC profile (base = off-peak): TH off_peak -> 43400; CC standard -> 21700.
        expect(rowOf('opencode').funding['th-agent'].request).toBe(43400);
        expect(rowOf('opencode').funding['cmd-go'].request).toBe(21700);
        // OK profile (base = off-peak): TH off_peak -> 9600.
        expect(rowOf('openkodo').funding['th-agent'].request).toBe(9600);
        // TH profile (base = peak): CC uses its peak row -> 5411; th-agent anchors native.
        expect(rowOf('tokenharbor').funding['cmd-go'].request).toBe(5411);
        expect(rowOf('tokenharbor').funding['th-agent'].request).toBe(2222);
    });

    it('falls back to native est when the plan provider has no pricing for the model', () => {
        const { qwen } = fundingOf(profileDb, 'commandcode');
        expect(qwen.funding['ok-lite'].request).toBe(9999);
        const openkodoProfile = fundingOf(profileDb, 'openkodo');
        expect(openkodoProfile.qwen.funding['ok-lite'].request).toBe(9999);
    });
});

describe('OpenKodo Go', () => {
    const openKodoFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    it('registers OpenKodo Go plan metadata and color', () => {
        expect(resolvePlanMeta(openKodoGoDb().plans[0]!)).toEqual({
            planId: 'ok-go',
            providerId: 'openkodo',
            label: 'OpenKodo Go',
            color: 'var(--pc-plan-ok-go)',
        });
    });

    it('shows the OpenKodo Go plan card with 5h/weekly percents and credit range', () => {
        const normalized = normalizePlanComparisonDatabase(openKodoGoDb(), openKodoFilters);
        const card = normalized.planCards[0]!;
        expect(card.limitPercent).toEqual({ '5h': 15, weekly: 30, monthly: 100 });
        expect(card.creditRange).toEqual({ min: 10, max: 120 });
        expect(card.modelCount).toBe(14);

        const html = renderToStaticMarkup(
            createElement(PlanComparisonPlanCards, {
                planCards: normalized.planCards,
                selection: {},
                onToggle: () => {},
            }),
        );
        expect(html).toContain('OpenKodo Go');
        expect(html).toContain('(Go)');
        expect(html).toContain('5h 15%');
        expect(html).toContain('Weekly 30%');
        expect(html).toContain('$10–$120');
        expect(html).toContain('14 models');
    });

    it('keeps OpenKodo Go funded in credit rows with no native request estimates', () => {
        const db = openKodoGoDb();
        const normalized = normalizePlanComparisonDatabase(db, openKodoFilters);
        expect(normalized.creditRows).toHaveLength(14);
        expect(normalized.dotRows).toEqual([]);
        expect(normalized.noRequestModelNames).toEqual([
            'Muse Ember 1.1',
            'DeepSeek V4.1 Flash 1017',
            'DeepSeek V4.1 Flash 1214',
            'DeepSeek V4.1 Flash Eco',
            'Claude Haiku 5.5',
            'DeepSeek V4.1 Flash Economy 1214',
            'DeepSeek V4 Pro 0813',
            'GLM-5.3',
            'MiniMax M4',
            'GLM-5.3 Flash',
            'Hunyuan 4 Flash',
            'Hunyuan 4',
            'Hunyuan 4.1 Flash',
            'GPT 6 Luna',
        ]);

        const creditByModel = new Map(db.plan_models.map((pm) => [pm.model_id, pm.monthly_credits_usd]));
        for (const row of normalized.creditRows) {
            expect(row.funding['ok-go']).toEqual({
                credit: creditByModel.get(row.model.id),
                request: null,
                boostMultiple: null,
                baseRequest: null,
            });
        }
        const fundingOf = (modelId: string) =>
            normalized.creditRows.find((r) => r.model.id === modelId)!.funding['ok-go'];
        expect(fundingOf('deepseek-v4.1-flash-economy-1214').credit).toBe(40);
        expect(fundingOf('deepseek-v4.1-flash-1017').credit).toBe(120);
    });

    it('recomputes the OpenKodo Go plan across profiles without Token Harbor boosts', () => {
        const profiles = ['opencode', 'commandcode', 'openkodo', 'tokenharbor'] as const;
        const matrix: Record<string, [number, number, number, number]> = {
            'muse-ember-1.1': [91500, 111000, 23000, 49407],
            'deepseek-v4.1-flash-1017': [260000, 308000, 57000, 64935],
            'deepseek-v4.1-flash-1214': [260000, 308000, 57000, 64935],
            'deepseek-v4.1-flash-economy': [43000, 51300, 9600, 10822],
            'claude-haiku-5.5': [29300, 37300, 11000, 32051],
            'deepseek-v4.1-flash-economy-1214': [116000, 137000, 24000, 27027],
            'deepseek-v4-pro': [5200, 7410, 1500, 2157],
            'glm-5.3': [4950, 5070, 1800, 8081],
            'minimax-m4': [10600, 11300, 2800, 7843],
            'glm-5.3-flash': [47400, 53100, 20000, 86538],
            'hy4-flash': [30400, 38100, 9000, 22471],
            hy4: [2260, 3060, 740, 2219],
            'hy4.1-flash': [30400, 38200, 9000, 22522],
            'gpt-6-luna': [35200, 37900, 11000, 32051],
        };

        for (const [modelId, requests] of Object.entries(matrix)) {
            profiles.forEach((profile, index) => {
                const normalized = normalizePlanComparisonDatabase(openKodoGoDb(), openKodoFilters, undefined, profile);
                const row = normalized.creditRows.find((r) => r.model.id === modelId)!;
                const request = requests[index]!;
                expect(row.funding['ok-go']).toMatchObject({
                    request,
                    baseRequest: request,
                    boostMultiple: null,
                });
            });
        }
    });
});

describe('sortRows', () => {
    it('exposes the 8 spec sort options without speed-desc', () => {
        expect(Object.keys(SORT_OPTIONS)).toEqual([
            'newest',
            'oldest',
            'name-asc',
            'name-desc',
            'context-desc',
            'intelligence-desc',
            'cheapest',
            'priciest',
        ]);
    });

    it('sorts all 8 modes, puts nulls last, and reads standard input price', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: false,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const rows = normalized.creditRows; // glm-5.2 (1.0), glm-5.10 (0.2), zero-req (null)

        expect(sortRows(rows, 'newest').map((r) => r.model.id)).toEqual(['glm-5.10', 'zero-req', 'glm-5.2']);
        expect(sortRows(rows, 'oldest').map((r) => r.model.id)).toEqual(['glm-5.2', 'zero-req', 'glm-5.10']);
        expect(sortRows(rows, 'name-asc').map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10', 'zero-req']);
        expect(sortRows(rows, 'name-desc').map((r) => r.model.id)).toEqual(['zero-req', 'glm-5.10', 'glm-5.2']);
        expect(sortRows(rows, 'context-desc').map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10', 'zero-req']);
        expect(sortRows(rows, 'intelligence-desc').map((r) => r.model.id)).toEqual(['glm-5.2', 'zero-req', 'glm-5.10']);
        expect(sortRows(rows, 'cheapest').map((r) => r.model.id)).toEqual(['glm-5.10', 'glm-5.2', 'zero-req']);
        expect(sortRows(rows, 'priciest').map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10', 'zero-req']);
    });

    it('hides cheapest and priciest from visible filter bar sort items while preserving sortRows compatibility', () => {
        expect(typeof PlanComparisonFilterBar).toBe('function');
        const visibleIds = VISIBLE_SORT_ITEMS.map((item) => item.id);
        expect(visibleIds).toEqual(['newest', 'oldest', 'name-asc', 'name-desc', 'context-desc', 'intelligence-desc']);
        expect(visibleIds).not.toContain('cheapest');
        expect(visibleIds).not.toContain('priciest');
    });
});

describe('modelInfoFields', () => {
    it('omits null fields, preserves 0.003, cleans float noise, and formats peak pricing', () => {
        const model: AIModel = {
            id: 'ds-flash',
            name: 'DeepSeek V4.1 Flash',
            context_window: 128_000,
            output_limit: 16_384,
            supports_text: true,
            supports_vision: false,
            supports_reasoning: true,
            intelligence_index: 3.5999999999999996,
            release_date: '2026-09-10',
        };
        const standard: ModelPricing = {
            provider_id: 'opencode',
            model_id: 'ds-flash',
            tier: 'standard',
            input: 0.15,
            output: 0.6,
            cache_read: 0.003,
            cache_write: null,
        };
        const peak: ModelPricing = {
            provider_id: 'opencode',
            model_id: 'ds-flash',
            tier: 'peak',
            peak_schedule: 'Mon-Fri 01:00-04:00, 06:00-10:00 UTC',
            input: 0.3,
            output: 1.2,
            cache_read: 0.006,
            cache_write: null,
        };

        const fields = modelInfoFields(model, standard, peak);
        const byLabel = Object.fromEntries(fields.map((f) => [f.label, f.value]));

        expect(fields[0]).toEqual({ label: 'Intelligence', value: '3.6' });
        expect(byLabel['Context']).toBe('128K');
        expect(byLabel['Output']).toBe('16.4K');
        expect(byLabel['Intelligence']).toBe('3.6');
        expect(byLabel['Input price']).toBe('$0.15/1M tokens');
        expect(byLabel['Output price']).toBe('$0.6/1M tokens');
        expect(byLabel['Cache read']).toBe('$0.003/1M tokens');
        expect(byLabel['Cache write']).toBeUndefined();
        expect(byLabel['Peak rate']).toBe('$0.3 / $1.2 per 1M');
        expect(byLabel['Peak hours (UTC)']).toBe('Mon-Fri 01:00-04:00, 06:00-10:00 UTC');
        expect(byLabel['Caps']).toBe('Text, Reasoning');
        expect(byLabel['Released']).toBe('Sep 10, 2026');
    });

    it('renders both time-of-day rates and highlights the active tier', () => {
        const model: AIModel = {
            id: 'ds-flash-1017',
            name: 'DeepSeek V4.1 Flash 1017',
            supports_text: true,
            supports_vision: false,
            supports_reasoning: true,
        };
        const peak: ModelPricing = {
            provider_id: 'tokenharbor',
            model_id: model.id,
            tier: 'standard',
            peak_schedule: 'Daily 00:00–14:00 UTC',
            peak_windows: [{ days: [1, 2, 3, 4, 5, 6, 7], start_minute_utc: 0, end_minute_utc: 840 }],
            input: 0.3,
            output: 1.2,
            cache_read: 0.006,
            cache_write: null,
        };
        const offPeak: ModelPricing = {
            provider_id: 'tokenharbor',
            model_id: model.id,
            tier: 'off_peak',
            input: 0.15,
            output: 0.6,
            cache_read: 0.003,
            cache_write: null,
        };
        const rates = resolveTimeOfDayRates({ standard: peak, peak: null, offPeak })!;

        const byLabel = new Map(
            modelInfoFields(model, peak, null, rates, {
                now: new Date('2026-12-15T02:00:00Z'),
                timeZone: 'Asia/Ho_Chi_Minh',
            }).map((f) => [f.label, f]),
        );

        expect(byLabel.get('Now')?.value).toBe('Peak · ends in 12h');
        expect(byLabel.get('Peak rate')?.value).toBe('$0.3 / $1.2 / cache $0.006 per 1M');
        expect(byLabel.get('Peak rate')?.active).toBe(true);
        expect(byLabel.get('Peak hours')?.value).toBe('Daily 07:00–21:00 (GMT+7)');
        expect(byLabel.get('Peak hours (UTC)')?.value).toBe('00:00–14:00 UTC');
        expect(byLabel.get('Off-peak rate')?.value).toBe('$0.15 / $0.6 / cache $0.003 per 1M');
        expect(byLabel.get('Off-peak rate')?.active).toBe(false);
        expect(byLabel.get('Off-peak hours')?.value).toBe('All other times');

        const offPeakFields = modelInfoFields(model, peak, null, rates, {
            now: new Date('2026-12-15T20:00:00Z'),
            timeZone: 'Asia/Ho_Chi_Minh',
        });
        const offNow = offPeakFields.find((f) => f.label === 'Now');
        expect(offNow?.value.startsWith('Off-peak · peak in ')).toBe(true);
        expect(offPeakFields.find((f) => f.label === 'Peak rate')?.active).toBe(false);
        expect(offPeakFields.find((f) => f.label === 'Off-peak rate')?.active).toBe(true);
    });

    it('omits empty specs cleanly', () => {
        const bare: AIModel = {
            id: 'bare',
            name: 'Bare Model',
            supports_text: false,
            supports_vision: false,
            supports_reasoning: false,
        };
        expect(modelInfoFields(bare, null, null)).toEqual([]);
    });
});

describe('fundingWithPlans & negative est_per_month', () => {
    it('shows funded credit with the deal suffix for boosted rows (no effective-quota display)', () => {
        const db = sampleDatabase();
        const pm = db.plan_models.find((r) => r.plan_id === 'oc-go' && r.model_id === 'glm-5.2')!;
        pm.boost_multiple = 2;
        pm.base_est_per_month = 300;
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const boostedRow = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        expect(fundingWithPlans(boostedRow, normalized.selectedPlans)[0]?.value).toBe('$10 · 600 req/mo (2× deal)');
    });

    it('does not double-apply the deal multiple under the opencode profile anchor', () => {
        const db = sampleDatabase();
        const pm = db.plan_models.find((r) => r.plan_id === 'oc-go' && r.model_id === 'glm-5.2')!;
        pm.boost_multiple = 2;
        pm.base_est_per_month = 300;
        const normalized = normalizePlanComparisonDatabase(
            db,
            {
                hideOldModels: true,
                oldBefore: DEFAULT_OLD_BEFORE,
                hideLowIntel: false,
                intelThreshold: DEFAULT_INTEL_THRESHOLD,
            },
            undefined,
            'opencode',
        );
        const boostedRow = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        expect(fundingWithPlans(boostedRow, normalized.selectedPlans)[0]?.value).toBe('$10 · 600 req/mo (2× deal)');
    });

    it('excludes negative est_per_month from dotRows and formats funding rows', () => {
        const db = sampleDatabase();
        db.plan_models[2]!.est_per_month = -5;
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });

        expect(normalized.dotRows.map((r) => r.model.id)).toEqual(['glm-5.2', 'glm-5.10']);
        expect(normalized.noRequestModelNames).toEqual(['Zero Req Model']);

        const glmRow = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        const zeroRow = normalized.creditRows.find((r) => r.model.id === 'zero-req')!;
        expect(fundingWithPlans(glmRow, normalized.selectedPlans)[0]?.value).toBe('$10 · 600 req/mo');
        expect(fundingWithPlans(zeroRow, normalized.selectedPlans)[0]?.value).toBe('$60 · — req/mo');
    });
});

describe('fetchedLabel & resolveRefreshOutcome', () => {
    it('formats timestamps in en-US UTC (24-hour clock)', () => {
        expect(fetchedLabel('2026-11-09T07:43:00Z')).toBe('Nov 9, 2026, 07:43 UTC');
        expect(fetchedLabel('2026-11-09T00:05:00Z')).toBe('Nov 9, 2026, 00:05 UTC');
        expect(fetchedLabel('not-a-date')).toBe('not-a-date');
    });

    it('carries mapping gaps through refresh outcome', () => {
        const current: SyncResult = {
            database: { providers: [], plans: [], models: [], pricing: [], plan_models: [] },
            fetchedAt: '',
            rolledBack: false,
        };
        const outcome = resolveRefreshOutcome(
            200,
            true,
            null,
            {
                database: current.database,
                fetchedAt: '2026-12-26T00:00:00Z',
                mappingGaps: [{ provider: 'openkodo', rawId: 'new-raw-id' }],
            },
            current,
        );
        expect(outcome.nextSyncState?.mappingGaps).toEqual([{ provider: 'openkodo', rawId: 'new-raw-id' }]);
    });

    it('formats the model map dialog rows with gaps highlighted', () => {
        const entries: ModelMapEntry[] = [
            {
                canonicalId: 'deepseek-v4.1-flash-1214',
                rawIds: [{ provider: 'opencode', rawId: 'deepseek-v4.1-flash' }],
            },
            { canonicalId: 'hy4.1-flash', rawIds: [{ provider: 'openkodo', rawId: 'tencent/hy4.1-flash' }] },
        ];
        expect(modelMapRows(entries, [])).toEqual([
            {
                canonicalId: 'deepseek-v4.1-flash-1214',
                provider: 'opencode',
                rawId: 'deepseek-v4.1-flash',
                isGap: false,
            },
            { canonicalId: 'hy4.1-flash', provider: 'openkodo', rawId: 'tencent/hy4.1-flash', isGap: false },
        ]);
        const withGap = modelMapRows(entries, [{ provider: 'openkodo', rawId: 'tencent/hy4.1-flash' }]);
        expect(withGap[1]?.isGap).toBe(true);
        expect(withGap[0]?.isGap).toBe(false);
    });

    it('sets an error banner on invalid or missing-database 200 OK payloads while preserving existing data', () => {
        const current: SyncResult = {
            database: sampleDatabase(),
            fetchedAt: '2026-11-09T07:43:00Z',
            rolledBack: false,
        };

        const nonJson = resolveRefreshOutcome(200, true, null, null, current);
        expect(nonJson.nextSyncState).toBeUndefined();
        expect(nonJson.banner).toEqual({
            kind: 'error',
            title: 'Refresh failed',
            message: 'Unexpected response while refreshing data.',
        });

        const missingDb = resolveRefreshOutcome(200, true, null, { fetchedAt: '2026-11-10T00:00:00Z' }, current);
        expect(missingDb.nextSyncState).toBeUndefined();
        expect(missingDb.banner?.kind).toBe('error');
    });

    it('handles 429 throttle and 502 error without wiping existing database', () => {
        const current: SyncResult = {
            database: sampleDatabase(),
            fetchedAt: '2026-11-09T07:43:00Z',
            rolledBack: false,
        };

        const throttled = resolveRefreshOutcome(429, false, '45', null, current);
        expect(throttled.nextSyncState).toBeUndefined();
        expect(throttled.banner?.kind).toBe('warning');
        expect(throttled.banner?.message).toContain('45s');

        const badGateway = resolveRefreshOutcome(502, false, null, { syncError: 'upstream timeout' }, current);
        expect(badGateway.nextSyncState).toBeUndefined();
        expect(badGateway.banner).toEqual({
            kind: 'error',
            title: 'Refresh failed',
            message: 'upstream timeout',
        });
    });
});

describe('chart-shared helpers', () => {
    it('flattens credit bars and skips null, non-positive, and non-finite credits', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const rows = normalized.creditRows;
        rows[1]!.funding['oc-go'] = { credit: 0, request: 3000, boostMultiple: null, baseRequest: 3000 };
        rows[2]!.funding['oc-go'] = { credit: Number.NaN, request: null, boostMultiple: null, baseRequest: null };

        const bars = buildCreditBarData(rows, normalized.selectedPlans);
        expect(bars.map((b) => b.key)).toEqual(['glm-5.2:oc-go']);
        expect(bars[0]?.credit).toBe(10);
        expect(bars[0]?.planLabel).toBe('OpenCode Go');
        expect(buildCreditBarData([], [])).toEqual([]);
    });

    it('flattens request dots and skips non-positive or non-finite request or credit values', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const rows = [...normalized.creditRows];
        rows[1]!.funding['oc-go'] = {
            credit: 200,
            request: Number.POSITIVE_INFINITY,
            boostMultiple: null,
            baseRequest: null,
        };

        const dots = buildRequestDotData(rows, normalized.selectedPlans);
        expect(dots.map((d) => d.key)).toEqual(['glm-5.2:oc-go']);
        expect(dots[0]?.request).toBe(600);
        expect(buildRequestDotData([], [])).toEqual([]);
    });

    it('computes safe log domains for empty, single-value, and multi-value datasets', () => {
        expect(computeSafeLogDomain([])).toEqual([1, 10]);
        expect(computeSafeLogDomain([{ request: 600 }])).toEqual([300, 1200]);
        const [lo, hi] = computeSafeLogDomain([{ request: 120 }, { request: 3000 }]);
        expect(lo).toBeGreaterThan(0);
        expect(lo).toBeLessThanOrEqual(120);
        expect(hi).toBeGreaterThanOrEqual(3000);
        expect(lo).toBeLessThan(hi);
    });

    it('builds grouped model tooltip content with active plan highlight, unfunded dashes, and model specs', () => {
        const db = sampleDatabase();
        db.plans.push({
            id: 'cmd-go',
            provider_id: 'command-code',
            name: 'Command Code Go',
            monthly_price_usd: 20,
            monthly_credit_usd: 50,
            has_api_access: false,
            limit_monthly_usd: 50,
        });
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        const datum = {
            key: 'glm-5.2:oc-go',
            modelId: row.model.id,
            modelName: row.label,
            planId: 'oc-go',
            planLabel: 'OpenCode Go',
            credit: 10,
            row,
        };
        const primaryPoint = {
            datum,
            x: 0,
            y: 0,
            xValue: 10,
            yValue: 'glm-5.2',
            key: datum.key,
            group: 'OpenCode Go',
            groupLabel: 'OpenCode Go',
            color: 'var(--pc-plan-oc-go)',
            markId: 'credit-bars',
            datumIndex: 0,
        } as unknown as ChartPoint<typeof datum>;
        const context: ChartTooltipContentContext = {
            primaryPoint,
            pinned: false,
            xLabel: '',
            yLabel: '',
            formatX: String,
            formatY: String,
        };

        expect(buildModelTooltipContent([], context, normalized.selectedPlans)).toEqual({
            title: '',
            rows: [],
        });

        const content = buildModelTooltipContent([primaryPoint], context, normalized.selectedPlans);
        expect(content.title).toBe('GLM-5.2');
        const ocRow = content.rows.find((r) => r.label === 'OpenCode Go');
        const cmdRow = content.rows.find((r) => r.label === 'Command Code Go');
        expect(ocRow?.active).toBe(true);
        expect(ocRow?.value).toBe('$10 · 600 req/mo');
        expect(cmdRow?.active).toBe(false);
        expect(cmdRow?.value).toBe('—');

        const labels = content.rows.map((r) => r.label);
        expect(labels).toContain('Intelligence');
        expect(labels).toContain('Context');
        expect(labels).toContain('Output');
        expect(labels).toContain('Caps');
        expect(labels).toContain('Released');
        // Prices come from the active plan's provider (opencode fixture rows).
        const byLabel = new Map(content.rows.map((r) => [r.label, r.value]));
        expect(byLabel.get('Input price')).toBe('$1/1M tokens');
        expect(byLabel.get('Output price')).toBe('$3/1M tokens');
        expect(byLabel.get('Cache read')).toBe('$0.003/1M tokens');
        expect(byLabel.get('Cache write')).toBe('$0.5/1M tokens');
        expect(byLabel.get('Peak rate')).toBe('$2 / $6 per 1M');
        expect(byLabel.get('Peak hours (UTC)')).toBe('Mon-Fri 01:00-04:00 UTC');

        const markup = renderToStaticMarkup(
            renderModelTooltipBody({
                content: {
                    title: 'GLM-5.10',
                    rows: [
                        ...content.rows.filter((r) => r.label !== 'Caps'),
                        { label: 'Caps', value: 'Text, Vision, Reasoning', active: false },
                    ],
                },
                defaultBody: null,
            } as unknown as Parameters<typeof renderModelTooltipBody>[0]),
        );
        expect(markup).toContain('data-cap="text"');
        expect(markup).toContain('data-cap="vision"');
        expect(markup).toContain('data-cap="reasoning"');
        expect(markup).toContain('<svg');
        expect(markup).not.toContain('Text, Vision, Reasoning');
    });

    it('shows no price fields when the active provider has no pricing row', () => {
        const db = sampleDatabase();
        db.plans.push({
            id: 'cmd-go',
            provider_id: 'command-code',
            name: 'Command Code Go',
            monthly_price_usd: 20,
            monthly_credit_usd: 50,
            has_api_access: false,
            limit_monthly_usd: 50,
        });
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        const datum = {
            key: 'glm-5.2:cmd-go',
            modelId: row.model.id,
            modelName: row.label,
            planId: 'cmd-go',
            planLabel: 'Command Code Go',
            credit: 10,
            row,
        };
        const primaryPoint = {
            datum,
            x: 0,
            y: 0,
            xValue: 10,
            yValue: 'glm-5.2',
            key: datum.key,
            group: 'Command Code Go',
            groupLabel: 'Command Code Go',
            color: '',
            markId: 'credit-bars',
            datumIndex: 0,
        } as unknown as ChartPoint<typeof datum>;
        const content = buildModelTooltipContent(
            [primaryPoint],
            {
                primaryPoint,
                pinned: false,
                xLabel: '',
                yLabel: '',
                formatX: String,
                formatY: String,
            },
            normalized.selectedPlans,
        );
        const labels = content.rows.map((r) => r.label);
        // command-code has no pricing rows in the fixture: show no prices at all
        // instead of silently substituting opencode's.
        for (const priceLabel of ['Input price', 'Output price', 'Cache read', 'Cache write', 'Peak rate']) {
            expect(labels).not.toContain(priceLabel);
        }
        expect(labels).toContain('Intelligence');
    });

    it('shows the active provider prices when providers price the same model differently', () => {
        const db: DatabasePayload = {
            providers: [
                { id: 'opencode', name: 'OpenCode Go' },
                { id: 'tokenharbor', name: 'Token Harbor' },
            ],
            plans: [
                {
                    id: 'oc-go',
                    provider_id: 'opencode',
                    name: 'OpenCode Go',
                    monthly_price_usd: 10,
                    monthly_credit_usd: 60,
                    has_api_access: true,
                    limit_monthly_usd: 60,
                },
                {
                    id: 'th-agent',
                    provider_id: 'tokenharbor',
                    name: 'Agent Pass',
                    monthly_price_usd: 1.99,
                    monthly_credit_usd: 10,
                    has_api_access: true,
                    limit_monthly_usd: 10,
                },
            ],
            models: [
                {
                    id: 'glm-5.3-flash',
                    name: 'GLM 5.3 Flash',
                    supports_text: true,
                    supports_vision: false,
                    supports_reasoning: false,
                    intelligence_index: 28,
                    release_date: '2026-10-01',
                },
            ],
            pricing: [
                {
                    provider_id: 'opencode',
                    model_id: 'glm-5.3-flash',
                    tier: 'standard',
                    input: 0.15,
                    output: 0.5,
                    cache_read: 0.03,
                },
                {
                    provider_id: 'tokenharbor',
                    model_id: 'glm-5.3-flash',
                    tier: 'standard',
                    input: 0.2,
                    output: 0.7,
                    cache_read: 0.04,
                },
            ],
            plan_models: [
                { plan_id: 'oc-go', model_id: 'glm-5.3-flash', monthly_credits_usd: 60, est_per_month: 1000 },
                { plan_id: 'th-agent', model_id: 'glm-5.3-flash', monthly_credits_usd: 10, est_per_month: 2000 },
            ],
        };
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        const contentFor = (planId: string, planLabel: string) => {
            const datum = {
                key: `glm-5.3-flash:${planId}`,
                modelId: row.model.id,
                modelName: row.label,
                planId,
                planLabel,
                credit: 10,
                row,
            };
            const point = {
                datum,
                x: 0,
                y: 0,
                xValue: 10,
                yValue: 'glm-5.3-flash',
                key: datum.key,
                group: planLabel,
                groupLabel: planLabel,
                color: '',
                markId: 'credit-bars',
                datumIndex: 0,
            } as unknown as ChartPoint<typeof datum>;
            return buildModelTooltipContent(
                [point],
                {
                    primaryPoint: point,
                    pinned: false,
                    xLabel: '',
                    yLabel: '',
                    formatX: String,
                    formatY: String,
                },
                normalized.selectedPlans,
            );
        };
        const inputPriceOf = (planId: string, planLabel: string) =>
            contentFor(planId, planLabel).rows.find((r) => r.label === 'Input price')?.value;
        expect(inputPriceOf('th-agent', 'Token Harbor Agent')).toBe('$0.2/1M tokens');
        expect(inputPriceOf('oc-go', 'OpenCode Go')).toBe('$0.15/1M tokens');
    });

    it('builds live peak/off-peak tooltip content for the active provider', () => {
        const db: DatabasePayload = {
            providers: [{ id: 'tokenharbor', name: 'Token Harbor' }],
            plans: [
                {
                    id: 'th-agent',
                    provider_id: 'tokenharbor',
                    name: 'Agent Pass',
                    monthly_price_usd: 1.99,
                    monthly_credit_usd: 10,
                    has_api_access: true,
                    limit_monthly_usd: 10,
                },
            ],
            models: [
                {
                    id: 'deepseek-v4.1-flash-1017',
                    name: 'DeepSeek V4.1 Flash 1017',
                    supports_text: true,
                    supports_vision: false,
                    supports_reasoning: true,
                    intelligence_index: 30,
                    release_date: '2026-10-01',
                },
            ],
            pricing: [
                {
                    provider_id: 'tokenharbor',
                    model_id: 'deepseek-v4.1-flash-1017',
                    tier: 'standard',
                    peak_schedule: 'Daily 00:00–14:00 UTC',
                    peak_windows: [{ days: [1, 2, 3, 4, 5, 6, 7], start_minute_utc: 0, end_minute_utc: 840 }],
                    input: 0.3,
                    output: 1.2,
                    cache_read: 0.006,
                },
                {
                    provider_id: 'tokenharbor',
                    model_id: 'deepseek-v4.1-flash-1017',
                    tier: 'off_peak',
                    input: 0.15,
                    output: 0.6,
                    cache_read: 0.003,
                },
            ],
            plan_models: [
                {
                    plan_id: 'th-agent',
                    model_id: 'deepseek-v4.1-flash-1017',
                    monthly_credits_usd: 10,
                    est_per_month: 2000,
                },
            ],
        };
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1017')!;
        const datum = {
            key: 'deepseek-v4.1-flash-1017:th-agent',
            modelId: row.model.id,
            modelName: row.label,
            planId: 'th-agent',
            planLabel: 'Token Harbor Agent',
            credit: 10,
            row,
        };
        const point = {
            datum,
            x: 0,
            y: 0,
            xValue: 10,
            yValue: 'deepseek-v4.1-flash-1017',
            key: datum.key,
            group: 'Token Harbor Agent',
            groupLabel: 'Token Harbor Agent',
            color: '',
            markId: 'credit-bars',
            datumIndex: 0,
        } as unknown as ChartPoint<typeof datum>;
        const content = buildModelTooltipContent(
            [point],
            {
                primaryPoint: point,
                pinned: false,
                xLabel: '',
                yLabel: '',
                formatX: String,
                formatY: String,
            },
            normalized.selectedPlans,
            { now: new Date('2026-12-15T02:00:00Z'), timeZone: 'Asia/Ho_Chi_Minh' },
        );
        const byLabel = new Map(content.rows.map((r) => [r.label, r]));
        expect(byLabel.get('Now')?.value).toBe('Peak · ends in 12h');
        expect(byLabel.get('Peak rate')?.value).toBe('$0.3 / $1.2 / cache $0.006 per 1M');
        expect(byLabel.get('Peak rate')?.active).toBe(true);
        expect(byLabel.get('Peak hours')?.value).toBe('Daily 07:00–21:00 (GMT+7)');
        expect(byLabel.get('Peak hours (UTC)')?.value).toBe('00:00–14:00 UTC');
        expect(byLabel.get('Off-peak rate')?.value).toBe('$0.15 / $0.6 / cache $0.003 per 1M');
        expect(byLabel.get('Off-peak rate')?.active).toBe(false);
        expect(content.timeRates?.peak.input).toBe(0.3);
        expect(content.model?.id).toBe('deepseek-v4.1-flash-1017');

        const markup = renderToStaticMarkup(
            renderModelTooltipBody({
                content: {
                    title: 'DeepSeek V4.1 Flash 1017',
                    rows: [
                        { label: 'Now', value: 'Peak · ends in 12h', active: false },
                        { label: 'Peak rate', value: '$0.3 / $1.2 per 1M', active: true },
                        { label: 'Off-peak rate', value: '$0.15 / $0.6 per 1M', active: false },
                    ],
                },
                defaultBody: null,
            } as unknown as Parameters<typeof renderModelTooltipBody>[0]),
        );
        expect(markup).toContain('data-active="true"');
        expect(markup).toContain('Peak rate');
    });

    it('falls back to preferred provider pricing when no plan is active', () => {
        const normalized = normalizePlanComparisonDatabase(sampleDatabase(), {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.2')!;
        const datum = {
            key: 'glm-5.2:oc-go',
            modelId: row.model.id,
            modelName: row.label,
            planId: 'oc-go',
            planLabel: 'OpenCode Go',
            credit: 10,
            row,
        };
        const point = {
            datum,
            x: 0,
            y: 0,
            xValue: 10,
            yValue: 'glm-5.2',
            key: datum.key,
            group: 'OpenCode Go',
            groupLabel: 'OpenCode Go',
            color: '',
            markId: 'credit-bars',
            datumIndex: 0,
        } as unknown as ChartPoint<typeof datum>;
        const content = buildModelTooltipContent(
            [point],
            {
                pinned: false,
                xLabel: '',
                yLabel: '',
                formatX: String,
                formatY: String,
            } as unknown as ChartTooltipContentContext,
            normalized.selectedPlans,
        );
        expect(content.rows.find((r) => r.label === 'Input price')?.value).toBe('$1/1M tokens');
    });

    it('builds label maps and monotonic chart heights with a 220px floor', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const labels = buildLabelMap(normalized.creditRows);
        expect(labels.get('glm-5.2')).toBe('GLM-5.2');

        expect(computeBarChartHeight(0, 0)).toBeGreaterThanOrEqual(220);
        expect(computeDotChartHeight(0)).toBeGreaterThanOrEqual(220);
        expect(computeBarChartHeight(12, 3)).toBeGreaterThan(computeBarChartHeight(4, 3));
        expect(computeBarChartHeight(12, 5)).toBeGreaterThan(computeBarChartHeight(12, 2));
        expect(computeDotChartHeight(12)).toBeGreaterThan(computeDotChartHeight(4));
        expect(computeBarChartHeight(12, 1)).toBe(computeDotChartHeight(12, 1));
    });
});

describe('createCreditBarChartDefinition', () => {
    it('compiles scene with distinct Y coordinates even when two models share the same display name', () => {
        const db = sampleDatabase();
        db.models.push({
            id: 'glm-5.2-alt',
            name: 'GLM-5.2',
            supports_text: true,
            supports_vision: false,
            supports_reasoning: true,
            intelligence_index: 30,
            release_date: '2026-09-02',
        });
        db.plan_models.push({
            plan_id: 'oc-go',
            model_id: 'glm-5.2-alt',
            monthly_credits_usd: 25,
            est_per_month: 800,
        });

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const scene = createChartRuntime().render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans),
            { width: 720, height: 320 },
        );
        expect(scene.points).toHaveLength(4);
        const glmPoints = scene.points.filter((p) => p.yValue === 'glm-5.2' || p.yValue === 'glm-5.2-alt');
        expect(glmPoints).toHaveLength(2);
        expect(glmPoints[0]!.y).not.toBe(glmPoints[1]!.y);
    });

    it('switches Chart 1 between Credit ($) and Requests/mo (log) with matching tip labels and separate plan lanes', () => {
        expect(formatCompactRequests(600)).toBe('600 req');
        expect(formatCompactRequests(2400)).toBe('2.4K req');
        expect(formatCompactRequests(15000)).toBe('15K req');
        expect(formatCompactRequests(0)).toBeNull();

        const db = sampleDatabase();
        db.plans.push({
            id: 'ok-go',
            provider_id: 'openkodo',
            name: 'Go',
            monthly_price_usd: 9.9,
            monthly_credit_usd: 120,
            has_api_access: true,
            limit_monthly_usd: 120,
        });
        db.plan_models.push({
            plan_id: 'ok-go',
            model_id: 'glm-5.2',
            monthly_credits_usd: 40,
            est_per_month: 600,
        });

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const runtime = createChartRuntime();

        const collectLabels = (nodes: readonly SceneNode[]): string[] => {
            const out: string[] = [];
            for (const node of nodes) {
                if (node.kind === 'group') out.push(...collectLabels(node.children));
                else if (node.kind === 'label' && node.key.includes('bar-labels:')) out.push(node.text);
            }
            return out;
        };

        const creditScene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'credit'),
            { width: 720, height: 320 },
        );
        expect(collectLabels(creditScene.nodes)).toEqual(['$10', '$40', '$200', '$60']);

        const reqDef = createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'requests');
        const reqScene = runtime.render(reqDef, { width: 720, height: 320 });
        expect(reqScene.points).toHaveLength(3);
        expect(collectLabels(reqScene.nodes)).toEqual(['600 req', '600 req', '3K req']);

        const goBar = reqScene.points.find((p) => (p.datum as { key?: string }).key === 'glm-5.2:oc-go')!;
        const otherBar = reqScene.points.find((p) => (p.datum as { key?: string }).key === 'glm-5.2:ok-go')!;
        expect(Math.abs(otherBar.y - goBar.y)).toBeGreaterThan(2);

        type RectNode = Extract<SceneNode, { kind: 'rect' }>;
        const rects: RectNode[] = [];
        const walkRects = (nodes: readonly SceneNode[]) => {
            for (const node of nodes) {
                if (node.kind === 'group') walkRects(node.children);
                else if (node.kind === 'rect' && node.interaction?.point) rects.push(node);
            }
        };
        walkRects(reqScene.nodes);
        expect(rects).toHaveLength(3);
        for (const rect of rects) {
            expect(rect.width).toBeGreaterThan(2);
        }
    });
});

describe('createRequestDotChartDefinition', () => {
    it('compiles scene with log X scale and handles single-point degenerate log domains cleanly', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const runtime = createChartRuntime();

        const multiScene = runtime.render(
            createRequestDotChartDefinition(normalized.dotRows, normalized.selectedPlans),
            { width: 720, height: 320 },
        );
        expect(multiScene.points).toHaveLength(2);
        for (const point of multiScene.points) {
            expect(Number.isFinite(point.x)).toBe(true);
            expect(Number.isFinite(point.y)).toBe(true);
        }

        const singleScene = runtime.render(
            createRequestDotChartDefinition(normalized.dotRows.slice(0, 1), normalized.selectedPlans),
            { width: 720, height: 220 },
        );
        expect(singleScene.points).toHaveLength(1);
        expect(Number.isFinite(singleScene.points[0]!.x)).toBe(true);
        expect(Number.isFinite(singleScene.points[0]!.y)).toBe(true);
    });

    it('groups all plan dots for a model row under focus: group-y (z: planLabel)', () => {
        const db = sampleDatabase();
        db.plans.push({
            id: 'cmd-go',
            provider_id: 'command-code',
            name: 'Command Code Go',
            monthly_price_usd: 20,
            monthly_credit_usd: 50,
            has_api_access: false,
            limit_monthly_usd: 50,
        });
        db.plan_models.push({
            plan_id: 'cmd-go',
            model_id: 'glm-5.2',
            monthly_credits_usd: 50,
            est_per_month: 2400,
        });

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const scene = createChartRuntime().render(
            createRequestDotChartDefinition(normalized.dotRows, normalized.selectedPlans),
            { width: 720, height: 320 },
        );
        const glmPrimary = scene.points.find((p) => p.yValue === 'glm-5.2')!;
        const grouped = focusGroupY.group(scene.points, { point: glmPrimary });
        expect(grouped).toHaveLength(2);
    });

    it('preserves readable plot height on 340px mobile with 7 plans and few models', () => {
        const db = sampleDatabase();
        db.plans = [
            {
                id: 'cmd-go',
                provider_id: 'cmd',
                name: 'Command Code Go',
                monthly_price_usd: 20,
                monthly_credit_usd: 50,
                has_api_access: false,
                limit_monthly_usd: 50,
            },
            {
                id: 'cmd-goat',
                provider_id: 'cmd',
                name: 'Command Code GOAT',
                monthly_price_usd: 200,
                monthly_credit_usd: 500,
                has_api_access: false,
                limit_monthly_usd: 500,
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
            {
                id: 'od-go',
                provider_id: 'od',
                name: 'OpenDesign Go',
                monthly_price_usd: 15,
                monthly_credit_usd: 45,
                has_api_access: false,
                limit_monthly_usd: 45,
            },
            {
                id: 'th-agent',
                provider_id: 'th',
                name: 'Token Harbor Agent',
                monthly_price_usd: 25,
                monthly_credit_usd: 80,
                has_api_access: false,
                limit_monthly_usd: 80,
            },
            {
                id: 'th-office',
                provider_id: 'th',
                name: 'Token Harbor Office',
                monthly_price_usd: 50,
                monthly_credit_usd: 160,
                has_api_access: false,
                limit_monthly_usd: 160,
            },
            {
                id: 'ok-go',
                provider_id: 'ok',
                name: 'OpenKodo Go',
                monthly_price_usd: 12,
                monthly_credit_usd: 40,
                has_api_access: false,
                limit_monthly_usd: 40,
            },
        ];
        for (const plan of db.plans) {
            if (plan.id === 'oc-go') continue;
            db.plan_models.push({
                plan_id: plan.id,
                model_id: 'glm-5.2',
                monthly_credits_usd: 30,
                est_per_month: 1200,
            });
        }
        // Also give zero-req a positive est_per_month so dotRows has 3 models (triggering the 220px floor).
        db.plan_models[2]!.est_per_month = 900;
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const runtime = createChartRuntime();

        const oneModelBarRows = normalized.creditRows.slice(0, 1);
        const barHeight = computeBarChartHeight(oneModelBarRows.length, normalized.selectedPlans.length);
        const barScene = runtime.render(createCreditBarChartDefinition(oneModelBarRows, normalized.selectedPlans), {
            width: 340,
            height: barHeight,
        });
        expect(barScene.chart.height).toBeGreaterThanOrEqual(7 * 8);

        const dotHeight = computeDotChartHeight(normalized.dotRows.length, normalized.selectedPlans.length);
        const dotScene = runtime.render(createRequestDotChartDefinition(normalized.dotRows, normalized.selectedPlans), {
            width: 340,
            height: dotHeight,
        });
        expect(dotScene.chart.height).toBeGreaterThanOrEqual(normalized.dotRows.length * 36);
    });

    it('rounds log X scale with .nice() and limits ticks to clean sparse log values', () => {
        const db = sampleDatabase();
        db.plan_models[0]!.est_per_month = 50;
        db.plan_models[1]!.est_per_month = 25600;
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: false,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const scene = createChartRuntime().render(
            createRequestDotChartDefinition(normalized.dotRows, normalized.selectedPlans),
            { width: 720, height: 320 },
        );
        const domain = scene.scales.x.domain as number[];
        expect(domain[0]).toBeLessThan(50);
        expect(domain[1]).toBeGreaterThan(25600);
        expect(scene.scales.x.ticks.length).toBeLessThanOrEqual(7);
        expect(scene.scales.x.ticks.some((t) => t.value === 1000)).toBe(true);
    });

    it('renders resolved colors and separate plan lanes for two plans', () => {
        const db = sampleDatabase();
        const secondPlan = {
            id: 'ok-go',
            provider_id: 'openkodo',
            name: 'Go',
            monthly_price_usd: 9.9,
            monthly_credit_usd: 120,
            has_api_access: true,
            limit_monthly_usd: 120,
        };
        db.plans.push(secondPlan);
        db.plan_models.push({
            plan_id: 'ok-go',
            model_id: 'glm-5.2',
            monthly_credits_usd: 40,
            est_per_5h: 400,
            est_per_week: 1000,
            est_per_month: 2000,
        });

        expect(resolvePlanMeta(secondPlan)).toEqual({
            planId: 'ok-go',
            providerId: 'openkodo',
            label: 'OpenKodo Go',
            color: 'var(--pc-plan-ok-go)',
        });

        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        expect(normalized.selectedPlans.map((p) => p.planId)).toEqual(['oc-go', 'ok-go']);

        const barData = buildCreditBarData(normalized.creditRows, normalized.selectedPlans);
        expect(
            barData
                .filter((d) => d.modelName === 'GLM-5.2')
                .map(({ key, modelId, planId, planLabel, credit }) => ({ key, modelId, planId, planLabel, credit })),
        ).toEqual([
            {
                key: 'glm-5.2:oc-go',
                modelId: 'glm-5.2',
                planId: 'oc-go',
                planLabel: 'OpenCode Go',
                credit: 10,
            },
            {
                key: 'glm-5.2:ok-go',
                modelId: 'glm-5.2',
                planId: 'ok-go',
                planLabel: 'OpenKodo Go',
                credit: 40,
            },
        ]);
    });

    it('only triggers pointer focus/tooltip directly on bars and dots, never on empty frame whitespace', () => {
        const db = sampleDatabase();
        const normalized = normalizePlanComparisonDatabase(db, {
            hideOldModels: true,
            oldBefore: DEFAULT_OLD_BEFORE,
            hideLowIntel: false,
            intelThreshold: DEFAULT_INTEL_THRESHOLD,
        });
        const runtime = createChartRuntime();

        const barDef = createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans);
        const barScene = runtime.render(barDef, { width: 720, height: 320 });
        expect(barDef.maxFocusDistance).toBe(0);

        // Locate the rendered rect for GLM-5.2 ($10 bar vs $200 max scale -> leaves empty plot space on the right).
        type RectNode = Extract<SceneNode, { kind: 'rect' }>;
        const barRects: { node: RectNode; ox: number; oy: number }[] = [];
        const walkRects = (nodes: readonly SceneNode[], ox = 0, oy = 0) => {
            for (const node of nodes) {
                if (node.kind === 'group') {
                    walkRects(node.children, ox + (node.translateX ?? 0), oy + (node.translateY ?? 0));
                } else if (node.kind === 'rect' && node.interaction?.point?.datum) {
                    barRects.push({ node, ox, oy });
                }
            }
        };
        walkRects(barScene.nodes);
        const shortBar = barRects.find(
            (r) => (r.node.interaction?.point?.datum as { modelId?: string })?.modelId === 'glm-5.2',
        )!;
        expect(shortBar).toBeDefined();

        // Inside the bar -> focuses the bar.
        const barCenterY = shortBar.oy + shortBar.node.y + shortBar.node.height / 2;
        const onBar = resolveChartPointerFocus(
            barScene,
            barDef.focus!,
            shortBar.ox + shortBar.node.x + shortBar.node.width / 2,
            barCenterY,
            barDef.maxFocusDistance!,
        );
        expect(onBar?.length).toBeGreaterThan(0);
        expect((onBar![0]!.datum as { modelId: string }).modelId).toBe('glm-5.2');

        // Empty whitespace to the right of the short bar at the exact same Y -> must NOT trigger focus/tooltip.
        const rightWhitespace = resolveChartPointerFocus(
            barScene,
            barDef.focus!,
            barScene.chart.x + barScene.chart.width - 4,
            barCenterY,
            barDef.maxFocusDistance!,
        );
        expect(rightWhitespace).toEqual([]);

        const dotDef = createRequestDotChartDefinition(normalized.dotRows, normalized.selectedPlans);
        const dotScene = runtime.render(dotDef, { width: 720, height: 320 });
        expect(dotDef.maxFocusDistance).toBe(0);

        const targetDot = dotScene.points[0]!;
        const onDot = resolveChartPointerFocus(
            dotScene,
            dotDef.focus!,
            targetDot.x,
            targetDot.y,
            dotDef.maxFocusDistance!,
        );
        expect(onDot?.length).toBeGreaterThan(0);

        const farFromDot = resolveChartPointerFocus(
            dotScene,
            dotDef.focus!,
            targetDot.x > dotScene.chart.x + dotScene.chart.width / 2
                ? dotScene.chart.x + 2
                : dotScene.chart.x + dotScene.chart.width - 2,
            targetDot.y,
            dotDef.maxFocusDistance!,
        );
        expect(farFromDot).toEqual([]);
        const tooltipCfg = buildModelTooltipConfig(normalized.selectedPlans);
        expect(tooltipCfg.portal).toBeDefined();
        expect(tooltipCfg.placement).toEqual(['right', 'left', 'top', 'bottom']);
    });
});

describe('theme helpers', () => {
    it('resolves stored theme override before system preference and toggles root classes cleanly', () => {
        expect(resolveTheme('dark', false)).toBe('dark');
        expect(resolveTheme('light', true)).toBe('light');
        expect(resolveTheme(null, true)).toBe('dark');
        expect(resolveTheme(null, false)).toBe('light');

        const store = new Map<string, string>();
        const mockStorage = {
            getItem: (key: string) => store.get(key) ?? null,
            setItem: (key: string, value: string) => {
                store.set(key, value);
            },
        };
        expect(readStoredTheme(mockStorage)).toBeNull();
        persistTheme('dark', mockStorage);
        expect(readStoredTheme(mockStorage)).toBe('dark');

        const classes = new Set<string>(['light']);
        const mockRoot = {
            classList: {
                toggle: (name: string, force?: boolean) => {
                    if (force) classes.add(name);
                    else classes.delete(name);
                    return classes.has(name);
                },
            },
            style: { colorScheme: '' },
        } as unknown as HTMLElement;

        applyThemeToDocument('dark', mockRoot);
        expect(classes.has('dark')).toBe(true);
        expect(classes.has('light')).toBe(false);
        expect(mockRoot.style.colorScheme).toBe('dark');

        applyThemeToDocument('light', mockRoot);
        expect(classes.has('light')).toBe(true);
        expect(classes.has('dark')).toBe(false);
        expect(mockRoot.style.colorScheme).toBe('light');
    });
});

describe('tokenharbor funding boost fields', () => {
    const boostDb: DatabasePayload = {
        providers: [
            { id: 'opencode', name: 'OpenCode Go' },
            { id: 'tokenharbor', name: 'Token Harbor' },
        ],
        plans: [
            {
                id: 'oc-go',
                provider_id: 'opencode',
                name: 'OpenCode Go',
                monthly_price_usd: 10,
                monthly_credit_usd: 60,
                has_api_access: true,
                limit_monthly_usd: 60,
            },
            {
                id: 'th-agent',
                provider_id: 'tokenharbor',
                name: 'Agent Pass',
                monthly_price_usd: 1.99,
                monthly_credit_usd: 10,
                has_api_access: true,
                limit_monthly_usd: 10,
            },
        ],
        models: [
            {
                id: 'glm-5.3-flash',
                name: 'GLM 5.3 Flash',
                context_window: 1_000_000,
                output_limit: 128_000,
                supports_text: true,
                supports_vision: true,
                supports_reasoning: false,
                intelligence_index: 28,
                release_date: '2026-10-01',
            },
        ],
        pricing: [
            {
                provider_id: 'opencode',
                model_id: 'glm-5.3-flash',
                tier: 'standard',
                input: 0.15,
                output: 0.5,
                cache_read: 0.03,
            },
            {
                provider_id: 'tokenharbor',
                model_id: 'glm-5.3-flash',
                tier: 'standard',
                input: 0.15,
                output: 0.5,
                cache_read: 0.03,
                cache_write: 0,
            },
        ],
        plan_models: [
            { plan_id: 'oc-go', model_id: 'glm-5.3-flash', monthly_credits_usd: 60, est_per_month: 115380 },
            {
                plan_id: 'th-agent',
                model_id: 'glm-5.3-flash',
                monthly_credits_usd: 10,
                est_per_month: 19230,
                boost_multiple: 2,
                base_est_per_month: 9615,
            },
        ],
    };
    const boostFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    it('exposes backend boost fields on the th-agent row (native profile)', () => {
        const normalized = normalizePlanComparisonDatabase(boostDb, boostFilters);
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        expect(row.funding['th-agent']).toMatchObject({ request: 19230, boostMultiple: 2, baseRequest: 9615 });
    });

    it('does not overlay TH deals on other providers (native profile)', () => {
        const normalized = normalizePlanComparisonDatabase(boostDb, boostFilters);
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        expect(row.funding['oc-go'].boostMultiple).toBeNull();
        expect(row.funding['oc-go'].baseRequest).toBe(115380);
        expect(row.funding['oc-go'].request).toBe(115380);
    });

    it('tokenharbor profile recomputes base/total from provider pricing', () => {
        const normalized = normalizePlanComparisonDatabase(boostDb, boostFilters, undefined, 'tokenharbor');
        const row = normalized.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        expect(row.funding['th-agent']).toMatchObject({ request: 19230, baseRequest: 9615 });
        // oc-go has no deal of its own: TH profile must not apply the rate boost to it.
        // $60 at GLM TH-shape cost .00104 -> 57692 unboosted (th-agent stays 19230 above).
        expect(row.funding['oc-go'].request).toBe(57692);
        expect(row.funding['oc-go'].boostMultiple).toBeNull();
        expect(row.funding['oc-go'].baseRequest).toBe(57692);
    });

    it('commandcode/openkodo profiles still apply the stored deal uplift to the total', () => {
        const cc = normalizePlanComparisonDatabase(boostDb, boostFilters, undefined, 'commandcode');
        const ccRow = cc.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        // CC shape on $10: 5900 unboosted; th-agent deal x2 -> 11800 total, base 5900.
        expect(ccRow.funding['th-agent']).toMatchObject({ request: 11800, baseRequest: 5900, boostMultiple: 2 });
        // oc-go has no stored deal: $60 CC-shape total stays unboosted.
        expect(ccRow.funding['oc-go']).toMatchObject({ request: 35400, baseRequest: 35400, boostMultiple: null });

        const ok = normalizePlanComparisonDatabase(boostDb, boostFilters, undefined, 'openkodo');
        const okRow = ok.creditRows.find((r) => r.model.id === 'glm-5.3-flash')!;
        // OK shape on $10: 2200 unboosted; th-agent deal x2 -> 4400 total, base 2200.
        expect(okRow.funding['th-agent']).toMatchObject({ request: 4400, baseRequest: 2200, boostMultiple: 2 });
    });

    it('tokenharbor profile on other providers prices uncached tokens at input, not cache_write', () => {
        const values = estimateProfileValues(
            'tokenharbor',
            60,
            { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: 0.99 },
            115380,
            'glm-5.3-flash',
            new Date(),
            'opencode',
        );
        // TH shape on input price: (2000*.15 + 8000*.03 + 1000*.5)/1e6 = .00104 -> floor(60/.00104)
        expect(values.request).toBe(57692);
    });

    it('tokenharbor anchor trusts stored boost after the frontend deal window expires', () => {
        const values = estimateProfileValues(
            'tokenharbor',
            10,
            { input: 0.3, output: 1.2, cache_read: 0.0015 },
            19230,
            'deepseek-v4.1-flash',
            new Date('2026-12-15T00:00:00Z'),
            'tokenharbor',
            9615,
        );
        expect(values).toEqual({ request: 19230, baseRequest: 9615 });
    });

    it('commandcode profile anchors native estimates on command-code plans', () => {
        const values = estimateProfileValues(
            'commandcode',
            10,
            { input: 0.15, output: 0.6, cache_read: 0.003 },
            23800,
            'deepseek-v4.1-flash-1214',
            undefined,
            'command-code',
        );
        // Default-shape recompute would give 25600; backend used the table row shape.
        expect(values.request).toBe(23800);
    });

    it('opencode profile mirrors backend roundSig(5h) then x5 rounding', () => {
        const values = estimateProfileValues(
            'opencode',
            6523.97,
            { input: 1, output: 1, cache_read: 1 },
            null,
            'unknown-model',
            undefined,
            'command-code',
        );
        // cost .06605 (default shape) -> ratio 98765; direct round3 = 98800,
        // backend parity: roundSig(.2*98765)=19800 -> x5 -> 99000.
        expect(values.request).toBe(99000);
    });

    it('filter bar offers the Token Harbor estimate profile', () => {
        const noop = () => {};
        const html = renderToStaticMarkup(
            createElement(PlanComparisonFilterBar, {
                sortOption: 'newest',
                onSortOptionChange: noop,
                estimateProfile: 'native',
                onEstimateProfileChange: noop,
                hideOldModels: false,
                onHideOldModelsChange: noop,
                oldBefore: '2026-09-02',
                onOldBeforeChange: noop,
                hideLowIntel: false,
                onHideLowIntelChange: noop,
                intelThreshold: 24,
                onIntelThresholdChange: noop,
                searchQuery: '',
                onSearchQueryChange: noop,
            }),
        );
        expect(html).toContain('Token Harbor');
        expect(html).toContain('value="tokenharbor"');
    });
});

describe('inferred promo deals', () => {
    const promoFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    it('infers the x2 deal for promo models and recomputes base totals per profile', () => {
        const expected1214 = [
            ['native', 10822, 5411],
            ['tokenharbor', 10822, 5411],
            ['commandcode', 51300, 25600],
            ['openkodo', 9600, 4800],
            ['opencode', 43400, 21700],
        ] as const;
        for (const [profile, request, baseRequest] of expected1214) {
            const row = normalizePlanComparisonDatabase(
                promoDealDb(),
                promoFilters,
                undefined,
                profile,
            ).creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1214')!;
            expect(row.funding['th-agent']).toMatchObject({ request, baseRequest, boostMultiple: 2 });
        }
        const expected1017 = [
            ['native', 5411],
            ['tokenharbor', 5411],
            ['commandcode', 25600],
            ['openkodo', 4800],
            ['opencode', 21700],
        ] as const;
        for (const [profile, request] of expected1017) {
            const row = normalizePlanComparisonDatabase(
                promoDealDb(),
                promoFilters,
                undefined,
                profile,
            ).creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1017')!;
            expect(row.funding['th-agent']).toMatchObject({ request, baseRequest: request, boostMultiple: null });
        }
    });

    it('falls back to native totals and stored base when promo pricing is missing', () => {
        const noPricing = promoDealDb();
        noPricing.pricing = [];
        const row = normalizePlanComparisonDatabase(noPricing, promoFilters, undefined, 'commandcode').creditRows.find(
            (r) => r.model.id === 'deepseek-v4.1-flash-1214',
        )!;
        expect(row.funding['th-agent']).toMatchObject({ request: 10822, baseRequest: 5411, boostMultiple: 2 });
    });

    it('does not infer a deal when promo base metadata is missing or invalid', () => {
        const missingBase = promoDealDb();
        delete missingBase.plan_models[0]!.base_est_per_month;
        const missingRow = normalizePlanComparisonDatabase(
            missingBase,
            promoFilters,
            undefined,
            'native',
        ).creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1214')!;
        expect(missingRow.funding['th-agent']).toMatchObject({
            request: 10822,
            baseRequest: 10822,
            boostMultiple: null,
        });

        // base == est, base > est (ratio < 1), and total/base = 1.004
        // (the ratio rounds to 1) must all fail to infer a deal.
        const invalidBases = [0, 10822, 20000, 10822 / 1.004];
        for (const invalid of invalidBases) {
            const invalidBase = promoDealDb();
            invalidBase.plan_models[0]!.base_est_per_month = invalid;
            const invalidRow = normalizePlanComparisonDatabase(
                invalidBase,
                promoFilters,
                undefined,
                'native',
            ).creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1214')!;
            expect(invalidRow.funding['th-agent']).toMatchObject({
                request: 10822,
                baseRequest: 10822,
                boostMultiple: null,
            });
            expect(Number.isNaN(invalidRow.funding['th-agent'].baseRequest)).toBe(false);
        }
    });

    it('shows the generic deal suffix for inferred promo deals', () => {
        const normalized = normalizePlanComparisonDatabase(promoDealDb(), promoFilters, undefined, 'native');
        const row = normalized.creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1214')!;
        expect(fundingWithPlans(row, normalized.selectedPlans)[0]?.value).toBe('$10 · 10,822 req/mo (2× deal)');
    });

    it('shows the generic deal footer only when a selected row has an inferred deal', () => {
        const normalized = normalizePlanComparisonDatabase(promoDealDb(), promoFilters, undefined, 'native');
        const renderChart = (rows: typeof normalized.creditRows) =>
            renderToStaticMarkup(
                createElement(PlanComparisonCreditBarChart, {
                    rows,
                    skipped: [],
                    plans: normalized.selectedPlans,
                    metric: 'credit',
                    onMetricChange: () => {},
                }),
            );
        expect(renderChart(normalized.creditRows)).toContain('Stacked segment = active model deal.');
        expect(
            renderChart(normalized.creditRows.filter((r) => r.model.id === 'deepseek-v4.1-flash-1017')),
        ).not.toContain('Stacked segment = active model deal.');
    });
});

describe('boost stacked segments & model-group background (Chart 1)', () => {
    const boostChartDb = (): DatabasePayload => ({
        providers: [{ id: 'opencode', name: 'OpenCode Go' }],
        plans: [
            {
                id: 'oc-go',
                provider_id: 'opencode',
                name: 'OpenCode Go',
                monthly_price_usd: 10,
                monthly_credit_usd: 60,
                has_api_access: true,
                limit_monthly_usd: 60,
            },
        ],
        models: [
            {
                id: 'glm-5.3-flash',
                name: 'GLM 5.3 Flash',
                context_window: 1_000_000,
                output_limit: 128_000,
                supports_text: true,
                supports_vision: true,
                supports_reasoning: false,
                intelligence_index: 28,
                release_date: '2026-10-01',
            },
            {
                id: 'plain-model',
                name: 'Plain Model',
                context_window: 128_000,
                output_limit: 8192,
                supports_text: true,
                supports_vision: false,
                supports_reasoning: true,
                intelligence_index: 30,
                release_date: '2026-10-01',
            },
        ],
        pricing: [],
        plan_models: [
            {
                plan_id: 'oc-go',
                model_id: 'glm-5.3-flash',
                monthly_credits_usd: 10,
                est_per_month: 19230,
                boost_multiple: 2,
                base_est_per_month: 9615,
            },
            { plan_id: 'oc-go', model_id: 'plain-model', monthly_credits_usd: 5, est_per_month: 5000 },
        ],
    });
    const boostFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    const collectLabels = (nodes: readonly SceneNode[]): string[] => {
        const out: string[] = [];
        for (const node of nodes) {
            if (node.kind === 'group') out.push(...collectLabels(node.children));
            else if (node.kind === 'label' && node.key.includes('bar-labels:')) out.push(node.text);
        }
        return out;
    };

    const collectRects = (nodes: readonly SceneNode[]) => {
        const out: Extract<SceneNode, { kind: 'rect' }>[] = [];
        const walk = (ns: readonly SceneNode[]) => {
            for (const node of ns) {
                if (node.kind === 'group') walk(node.children);
                else if (node.kind === 'rect') out.push(node);
            }
        };
        walk(nodes);
        return out;
    };

    it('carries boostMultiple/baseValue on credit and request datums', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const creditData = buildCreditBarData(normalized.creditRows, normalized.selectedPlans);
        const glmCredit = creditData.find((d) => d.modelId === 'glm-5.3-flash')!;
        expect(glmCredit.credit).toBe(10);
        expect(glmCredit.boostMultiple).toBe(2);
        expect(glmCredit.baseValue).toBe(10);
        const plainCredit = creditData.find((d) => d.modelId === 'plain-model')!;
        expect(plainCredit.boostMultiple).toBeNull();
        expect(plainCredit.baseValue).toBe(5);

        const requestData = buildRequestDotData(normalized.dotRows, normalized.selectedPlans);
        const glmRequest = requestData.find((d) => d.modelId === 'glm-5.3-flash')!;
        expect(glmRequest.request).toBe(19230);
        expect(glmRequest.boostMultiple).toBe(2);
        expect(glmRequest.baseValue).toBe(9615);
    });

    it('credit metric: bonus segment datum spans credit→credit×multiple and domain covers the total', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const runtime = createChartRuntime();
        const scene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'credit'),
            { width: 720, height: 320 },
        );
        const boostPoints = scene.points.filter((p) => (p.datum as { key?: string }).key?.includes(':boost'));
        expect(boostPoints).toHaveLength(1);
        const datum = boostPoints[0]!.datum as { credit: number; boostMultiple: number; baseValue: number };
        expect(datum.credit).toBe(10);
        expect(datum.boostMultiple).toBe(2);
        expect(datum.baseValue).toBe(10);
        const domain = scene.scales.x.domain as number[];
        expect(Math.max(...domain)).toBeGreaterThanOrEqual(20);
        // Credit tip reads the boosted effective total at the stacked bar end.
        expect(collectLabels(scene.nodes)).toContain('$20');
        expect(collectLabels(scene.nodes)).toContain('$5');
    });

    it('requests metric: bonus segment datum spans baseRequest→request total', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const runtime = createChartRuntime();
        const scene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'requests'),
            { width: 720, height: 320 },
        );
        const boostPoints = scene.points.filter((p) => (p.datum as { key?: string }).key?.includes(':boost'));
        expect(boostPoints).toHaveLength(1);
        const datum = boostPoints[0]!.datum as { request: number; baseValue: number; boostMultiple: number };
        expect(datum.baseValue).toBe(9615);
        expect(datum.request).toBe(19230);
        expect(datum.boostMultiple).toBe(2);
        expect(collectLabels(scene.nodes)).toContain('19K req');
    });

    it('non-boosted rows produce no bonus points', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const plainRows = normalized.creditRows.filter((r) => r.model.id === 'plain-model');
        const runtime = createChartRuntime();
        const scene = runtime.render(createCreditBarChartDefinition(plainRows, normalized.selectedPlans, 'credit'), {
            width: 720,
            height: 320,
        });
        expect(scene.points.filter((p) => (p.datum as { key?: string }).key?.includes(':boost'))).toHaveLength(0);
        expect(scene.points).toHaveLength(1);
    });

    it('rounds only the outer corners at the boost junction so segments are seamless', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const runtime = createChartRuntime();
        const scene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'credit'),
            { width: 720, height: 320 },
        );

        type RectNode = Extract<SceneNode, { kind: 'rect' }>;
        const radiiOf = (rect: RectNode): readonly number[] =>
            rect.cornerRadii ?? [rect.radius ?? 0, rect.radius ?? 0, rect.radius ?? 0, rect.radius ?? 0];
        const rectByKey = new Map<string, RectNode>();
        const walk = (nodes: readonly SceneNode[]) => {
            for (const node of nodes) {
                if (node.kind === 'group') walk(node.children);
                else if (node.kind === 'rect' && node.interaction?.point) {
                    const key = (node.interaction.point.datum as { key?: string }).key;
                    if (key) rectByKey.set(key, node);
                }
            }
        };
        walk(scene.nodes);

        // [topLeft, topRight, bottomRight, bottomLeft]: junction corners square, outer corners rounded.
        expect(radiiOf(rectByKey.get('glm-5.3-flash:oc-go')!)).toEqual([4, 0, 0, 4]);
        expect(radiiOf(rectByKey.get('glm-5.3-flash:oc-go:boost')!)).toEqual([0, 4, 4, 0]);
        expect(radiiOf(rectByKey.get('plain-model:oc-go')!)).toEqual([4, 4, 4, 4]);
    });

    it('background mark emits one rect per model row before the bars', () => {
        const normalized = normalizePlanComparisonDatabase(boostChartDb(), boostFilters);
        const runtime = createChartRuntime();
        const scene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'credit'),
            { width: 720, height: 320 },
        );
        const rects = collectRects(scene.nodes);
        const backgrounds = rects.filter((r) => r.key.startsWith('model-group-background:'));
        expect(backgrounds).toHaveLength(normalized.creditRows.length);
        expect(rects[0]!.key.startsWith('model-group-background:')).toBe(true);
        for (const rect of backgrounds) {
            expect(rect.width).toBeGreaterThan(100);
            expect(rect.height).toBeGreaterThan(0);
        }
    });

    it('renders inferred promo deals as stacked segments on both metrics', () => {
        const normalized = normalizePlanComparisonDatabase(promoDealDb(), boostFilters, undefined, 'native');
        const row = normalized.creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-1214')!;
        expect(row.funding['th-agent']).toMatchObject({ request: 10822, baseRequest: 5411, boostMultiple: 2 });
        expect(
            buildCreditBarData(normalized.creditRows, normalized.selectedPlans).find(
                (d) => d.modelId === 'deepseek-v4.1-flash-1214',
            ),
        ).toMatchObject({ credit: 10, boostMultiple: 2, baseValue: 10 });
        expect(
            buildRequestDotData(normalized.dotRows, normalized.selectedPlans).find(
                (d) => d.modelId === 'deepseek-v4.1-flash-1214',
            ),
        ).toMatchObject({ request: 10822, boostMultiple: 2, baseValue: 5411 });
        const runtime = createChartRuntime();
        const creditScene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'credit'),
            { width: 720, height: 320 },
        );
        const creditBoost = creditScene.points.find((p) => (p.datum as { key?: string }).key?.includes(':boost'));
        expect(creditBoost?.datum).toMatchObject({ boostMultiple: 2, credit: 10, baseValue: 10 });
        expect(collectLabels(creditScene.nodes)).toContain('$20');
        const requestScene = runtime.render(
            createCreditBarChartDefinition(normalized.creditRows, normalized.selectedPlans, 'requests'),
            { width: 720, height: 320 },
        );
        const requestBoost = requestScene.points.find((p) => (p.datum as { key?: string }).key?.includes(':boost'));
        expect(requestBoost?.datum).toMatchObject({ request: 10822, boostMultiple: 2, baseValue: 5411 });
        expect(collectLabels(requestScene.nodes)).toContain('11K req');
    });
});

describe('Vercel Token Pass', () => {
    const vercelFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    it('registers Vercel Token Pass plan metadata and color', () => {
        const pass = resolvePlanMeta(vercelTokenPassDb().plans[0]!);
        expect(pass).toEqual({
            planId: 'vc-pass',
            providerId: 'vercel',
            label: 'Vercel Token Pass',
            color: 'var(--pc-plan-vc-pass)',
        });
    });

    it('shows the Vercel plan card with 5h percent and effective credit range', () => {
        const normalized = normalizePlanComparisonDatabase(vercelTokenPassDb(), vercelFilters);
        const pass = normalized.planCards.find((card) => card.id === 'vc-pass')!;
        expect(pass.limitPercent).toEqual({ '5h': 20, weekly: null, monthly: 100 });
        expect(pass.creditRange).toEqual({ min: 25, max: 100 });
        expect(pass.modelCount).toBe(8);
        const html = renderToStaticMarkup(
            createElement(PlanComparisonPlanCards, {
                planCards: normalized.planCards,
                selection: {},
                onToggle: () => {},
            }),
        );
        expect(html).toContain('5h 20%');
        expect(html).toContain('$25–$100');
    });

    it('keeps Vercel funded in credit rows with no native request estimates', () => {
        const normalized = normalizePlanComparisonDatabase(vercelTokenPassDb(), vercelFilters);
        expect(normalized.creditRows).toHaveLength(8);
        expect(normalized.dotRows).toEqual([]);
        expect(normalized.noRequestModelNames).toEqual([
            'Kimi K3',
            'Kimi K3.1 Pro',
            'GLM 5.3',
            'GLM 5.3 Flash',
            'DeepSeek V4.1 Flash',
            'DeepSeek V4.1 Flash 1017',
            'DeepSeek V4.1 Flash 1214',
            'Amazon Ergo 1.0',
        ]);
        for (const row of normalized.creditRows) {
            expect(row.funding['vc-pass']).toEqual({
                credit: row.funding['vc-pass']!.credit,
                request: null,
                boostMultiple: null,
                baseRequest: null,
            });
        }
        const glm = normalized.creditRows.find((r) => r.model.id === 'glm-5.3')!;
        expect(glm.funding['vc-pass']!.credit).toBe(100);
    });

    it('recomputes the Vercel plan across profiles without Token Harbor boosts', () => {
        const expected: Array<[string, number, number, number, number]> = [
            // modelId, opencode, commandcode, openkodo, tokenharbor
            ['glm-5.3', 6600, 6770, 2500, 10775],
            ['glm-5.3-flash', 13200, 14700, 5600, 24038],
            ['deepseek-v4.1-flash-1017', 109000, 128000, 24000, 54112],
            ['kimi-k3', 815, 1230, 380, 1068],
            ['ergo-1.0', 7150, 8620, 1700, 4770],
        ];
        const profiles = ['opencode', 'commandcode', 'openkodo', 'tokenharbor'] as const;
        for (const [modelId, ...requests] of expected) {
            profiles.forEach((profile, index) => {
                const row = normalizePlanComparisonDatabase(
                    vercelTokenPassDb(),
                    vercelFilters,
                    undefined,
                    profile,
                ).creditRows.find((r) => r.model.id === modelId)!;
                expect(row.funding['vc-pass']).toMatchObject({
                    request: requests[index],
                    baseRequest: requests[index],
                    boostMultiple: null,
                });
            });
        }
    });
});

describe('OpenDesign Go', () => {
    const openDesignFilters = {
        hideOldModels: true,
        oldBefore: DEFAULT_OLD_BEFORE,
        hideLowIntel: false,
        intelThreshold: DEFAULT_INTEL_THRESHOLD,
    };

    it('registers OpenDesign Go plan metadata and color', () => {
        const plan = resolvePlanMeta(openDesignGoDb().plans[0]!);
        expect(plan).toEqual({
            planId: 'od-go',
            providerId: 'opendesign',
            label: 'OpenDesign Go',
            color: 'var(--pc-plan-od-go)',
        });
    });

    it('shows the OpenDesign plan card with 5h percent and effective credit range', () => {
        const normalized = normalizePlanComparisonDatabase(openDesignGoDb(), openDesignFilters);
        const card = normalized.planCards.find((c) => c.id === 'od-go')!;
        expect(card.limitPercent).toEqual({ '5h': 8.18, weekly: 25, monthly: 100 });
        expect(card.creditRange).toEqual({ min: 15, max: 220 });
        expect(card.modelCount).toBe(16);
        const html = renderToStaticMarkup(
            createElement(PlanComparisonPlanCards, {
                planCards: normalized.planCards,
                selection: {},
                onToggle: () => {},
            }),
        );
        expect(html).toContain('5h 8.18%');
        expect(html).toContain('Weekly 25%');
        expect(html).toContain('$15–$220');
    });

    it('keeps OpenDesign funded in credit rows with no native request estimates', () => {
        const normalized = normalizePlanComparisonDatabase(openDesignGoDb(), openDesignFilters);
        expect(normalized.creditRows).toHaveLength(16);
        expect(normalized.dotRows).toEqual([]);
        expect(normalized.noRequestModelNames).toEqual([
            'DeepSeek V4 Pro',
            'Kimi K2.7 Code',
            'Hunyuan 4 Flash',
            'Hy4 Preview',
            'Claude Haiku 5.5',
            'MiMo V2.6 Pro',
            'GPT-6 Luna',
            'MiniMax M4',
            'MiniMax M3.1 Flash',
            'GLM-5.3 Flash',
            'DeepSeek V4 Flash Vision Exp',
            'MiMo V2.6 Flash',
            'DeepSeek V4 Flash',
            'Kimi K3.2 Flash',
            'DeepSeek V4.1 Flash 1214',
            'DeepSeek V4.1 Flash Eco',
        ]);
        for (const row of normalized.creditRows) {
            expect(row.funding['od-go']).toEqual({
                credit: row.funding['od-go']!.credit,
                request: null,
                boostMultiple: null,
                baseRequest: null,
            });
        }
        const eco = normalized.creditRows.find((r) => r.model.id === 'deepseek-v4.1-flash-economy')!;
        expect(eco.funding['od-go']!.credit).toBe(220);
    });

    it('recomputes the OpenDesign plan across profiles without Token Harbor boosts', () => {
        const expected: Array<[string, number, number, number, number]> = [
            // modelId, opencode, commandcode, openkodo, tokenharbor
            ['deepseek-v4-pro', 52000, 74100, 15000, 43153],
            ['glm-5.3-flash', 63000, 70800, 26000, 115384],
            ['deepseek-v4.1-flash-1214', 760000, 897000, 160000, 378787],
            ['deepseek-v4.1-flash-economy', 675000, 806000, 150000, 340136],
        ];
        const profiles = ['opencode', 'commandcode', 'openkodo', 'tokenharbor'] as const;
        for (const [modelId, ...requests] of expected) {
            profiles.forEach((profile, index) => {
                const row = normalizePlanComparisonDatabase(
                    openDesignGoDb(),
                    openDesignFilters,
                    undefined,
                    profile,
                ).creditRows.find((r) => r.model.id === modelId)!;
                expect(row.funding['od-go']).toMatchObject({
                    request: requests[index],
                    baseRequest: requests[index],
                    boostMultiple: null,
                });
            });
        }
    });
});
