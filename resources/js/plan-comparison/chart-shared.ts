import { colorLegend, colorLegendItems, createMark } from '@tanstack/charts';
import type {
    ChartPoint,
    ChartTooltipContent,
    ChartTooltipContentContext,
    ChartTooltipRow,
    SceneLabel,
    SceneRect,
} from '@tanstack/charts';
import { motion } from '@tanstack/charts/motion';
import { scaleBand } from '@tanstack/charts/scales/band';
import { tooltip } from '@tanstack/charts/tooltip';
import { portal } from '@tanstack/charts/tooltip/portal';
import { fundingWithPlans, modelInfoFields, resolveTimeOfDayRates } from './model-info';
import type { ModelInfoOptions, TimeOfDayRates } from './model-info';
import type { EnrichedModelRow, PlanQuota } from './normalize';
import type { PlanComparisonPlanMeta } from './plan-colors';
import type { AIModel, ModelPricing } from './types';

export interface ModelTooltipContent extends ChartTooltipContent {
    model?: AIModel;
    pricing?: ModelPricing | null;
    peakPricing?: ModelPricing | null;
    timeRates?: TimeOfDayRates | null;
}

export interface CreditBarDatum {
    key: string;
    modelId: string;
    modelName: string;
    planId: string;
    planLabel: string;
    credit: number;
    boostMultiple: number | null;
    /** Metric-dependent segment base: funded credit for the credit metric. */
    baseValue: number;
    quota: PlanQuota | null;
    row: EnrichedModelRow;
}

export interface RequestDotDatum extends CreditBarDatum {
    request: number;
}

export function isBoostedDatum(datum: { boostMultiple: number | null }): boolean {
    return datum.boostMultiple != null && datum.boostMultiple > 1;
}

function positiveQuotaValue(value: number | null | undefined, fallback: number): number {
    return value != null && Number.isFinite(value) && value > 0 ? value : fallback;
}

/** Peak-floor / flat credit segment end. Published monthly quota is fixed per plan/model. */
export function creditBarFloor(datum: Pick<CreditBarDatum, 'credit' | 'quota'>): number {
    return positiveQuotaValue(datum.credit, datum.credit);
}

/** Credit bar end (published monthly quota; unchanged by peak/off-peak rates). */
export function creditBarCeiling(datum: Pick<CreditBarDatum, 'credit' | 'quota'>): number {
    return positiveQuotaValue(datum.credit, datum.credit);
}

export function isSplitQuotaDatum(_datum: { quota: PlanQuota | null }): boolean {
    return false;
}

/** Effective stacked-bar total for the credit metric (off-peak ceiling × deal multiple). */
export function creditBarTotal(datum: Pick<CreditBarDatum, 'credit' | 'boostMultiple' | 'quota'>): number {
    const ceiling = creditBarCeiling(datum);
    return isBoostedDatum(datum) ? ceiling * (datum.boostMultiple as number) : ceiling;
}

/** Unboosted request-floor segment end (solid request bar). */
export function requestBarFloor(datum: Pick<RequestDotDatum, 'baseValue' | 'quota'>): number {
    return positiveQuotaValue(datum.quota?.baseRequestFloor, datum.baseValue);
}

/** Unboosted request-ceiling segment end (off-peak bonus segment end). */
export function requestBarCeiling(datum: Pick<RequestDotDatum, 'baseValue' | 'quota'>): number {
    return positiveQuotaValue(datum.quota?.baseRequestCeiling, datum.baseValue);
}

export function requestBarTotal(datum: Pick<RequestDotDatum, 'request' | 'quota'>): number {
    return positiveQuotaValue(datum.quota?.requestCeiling, datum.request);
}

export function isSplitRequestDatum(datum: Pick<RequestDotDatum, 'baseValue' | 'quota'>): boolean {
    return (
        datum.quota?.kind === 'peak-split' &&
        requestBarCeiling(datum) > requestBarFloor(datum) &&
        requestBarFloor(datum) > 0
    );
}

const MIN_CHART_HEIGHT = 220;
const CHART_CHROME_HEIGHT = 76;
const MIN_ROW_HEIGHT = 36;

export function createChartMotionRenderer() {
    return motion({
        transition: { type: 'tween', duration: 240, easing: 'ease-out' },
        respectReducedMotion: true,
    });
}

export function buildLabelMap(rows: readonly EnrichedModelRow[]): Map<string, string> {
    return new Map(rows.map((row) => [row.model.id, row.label]));
}

function isPositiveFinite(value: number | null | undefined): value is number {
    return value != null && Number.isFinite(value) && value > 0;
}

function collectPlanData<T>(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
    pick: (
        base: Omit<CreditBarDatum, 'credit' | 'boostMultiple' | 'baseValue'>,
        funding: EnrichedModelRow['funding'][string] | undefined,
    ) => T | null,
): T[] {
    const out: T[] = [];
    for (const row of rows) {
        for (const plan of plans) {
            const datum = pick(
                {
                    key: `${row.model.id}:${plan.planId}`,
                    modelId: row.model.id,
                    modelName: row.label,
                    planId: plan.planId,
                    planLabel: plan.label,
                    quota: row.quota?.[plan.planId] ?? null,
                    row,
                },
                row.funding[plan.planId],
            );
            if (datum != null) out.push(datum);
        }
    }
    return out;
}

export function buildCreditBarData(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
): CreditBarDatum[] {
    return collectPlanData(rows, plans, (base, funding) =>
        isPositiveFinite(funding?.credit)
            ? {
                  ...base,
                  credit: funding.credit,
                  boostMultiple: funding.boostMultiple ?? null,
                  baseValue: funding.credit,
              }
            : null,
    );
}

export function buildRequestDotData(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
): RequestDotDatum[] {
    return collectPlanData(rows, plans, (base, funding) => {
        if (!funding || !isPositiveFinite(funding.credit) || !isPositiveFinite(funding.request)) return null;
        const baseValue =
            isPositiveFinite(funding.baseRequest) && funding.baseRequest <= funding.request
                ? funding.baseRequest
                : funding.request;
        return {
            ...base,
            credit: funding.credit,
            request: funding.request,
            boostMultiple: funding.boostMultiple ?? null,
            baseValue,
        };
    });
}

export function buildModelYAxis(labelById: ReadonlyMap<string, string>) {
    return {
        line: false,
        ticks: {
            size: 0,
            padding: 8,
            format: (id: string) => labelById.get(id) ?? id,
        },
    };
}

export function computeSafeLogDomain(points: readonly Pick<RequestDotDatum, 'request'>[]): [number, number] {
    let min = Infinity;
    let max = 0;
    for (const point of points) {
        if (!isPositiveFinite(point.request)) continue;
        if (point.request < min) min = point.request;
        if (point.request > max) max = point.request;
    }
    if (!Number.isFinite(min) || max <= 0) return [1, 10];
    if (min === max) return [min / 2, max * 2];
    return [min, max];
}

export function computeLogTickValues(domain: readonly [number, number], maxCount: number): number[] {
    const [lo, hi] = domain;
    if (!(lo > 0) || !(hi > lo)) return [1, 10];
    const minExp = Math.floor(Math.log10(lo));
    const maxExp = Math.ceil(Math.log10(hi));
    const decades: number[] = [];
    for (let e = minExp; e <= maxExp; e++) {
        const v = 10 ** e;
        if (v >= lo * 0.999999 && v <= hi * 1.000001) decades.push(v);
    }
    const budget = Math.max(2, Math.floor(maxCount));
    if (decades.length >= 3 && decades.length <= budget) return decades;

    const candidates: number[] = [];
    for (let e = minExp; e <= maxExp; e++) {
        const base = 10 ** e;
        const triple = 3 * base;
        if (base >= lo * 0.999999 && base <= hi * 1.000001) candidates.push(base);
        if (triple >= lo * 0.999999 && triple <= hi * 1.000001) candidates.push(triple);
    }
    const pool = decades.length > budget ? decades : candidates;
    if (pool.length <= budget) return pool.length > 0 ? pool : [lo, hi];

    const picked: number[] = [];
    for (let i = 0; i < budget; i++) {
        const idx = Math.round((i * (pool.length - 1)) / (budget - 1));
        const tick = pool[idx];
        if (tick != null && !picked.includes(tick)) picked.push(tick);
    }
    return picked;
}

function computeChartHeight(rowCount: number, planCount: number): number {
    const safeRows = Math.max(0, rowCount);
    const safePlans = Math.max(1, planCount);
    const rowHeight = Math.max(MIN_ROW_HEIGHT, safePlans * 16 + 10);
    const legend = safePlans > 1 ? Math.min(safePlans, 7) * 14 : 0;
    return Math.max(MIN_CHART_HEIGHT, CHART_CHROME_HEIGHT + legend + safeRows * rowHeight);
}

export function computeBarChartHeight(rowCount: number, planCount: number): number {
    return computeChartHeight(rowCount, planCount);
}

export function computeDotChartHeight(rowCount: number, planCount = 1): number {
    return computeChartHeight(rowCount, planCount);
}

export function formatCompactRequests(value: number | null | undefined): string | null {
    if (value == null || !Number.isFinite(value) || value <= 0) return null;
    if (value >= 1_000_000) {
        const m = value / 1_000_000;
        return `${Number.isInteger(m) ? m : m.toFixed(1).replace(/\.0$/, '')}M req`;
    }
    if (value >= 1_000) {
        const k = value / 1_000;
        return `${k >= 10 || Number.isInteger(k) ? Math.round(k) : k.toFixed(1).replace(/\.0$/, '')}K req`;
    }
    return `${Math.round(value)} req`;
}

/** Draws non-interactive tip labels beside grouped horizontal bars on their matching plan sub-bands. */
export function createBarTipLabelMark<TDatum extends { key: string; modelId: string; planLabel?: string }>(
    source: readonly TDatum[],
    options: {
        id: string;
        x: (datum: TDatum) => number;
        text: (datum: TDatum) => string | null;
        planDomain?: readonly string[];
        dx?: number;
        fontSize?: number;
    },
) {
    const dx = options.dx ?? 6;
    const fontSize = options.fontSize ?? 10;
    return createMark<TDatum, number, string>(() => ({
        id: options.id,
        channels: {
            x: { scale: 'x', values: source.map(options.x).filter(Number.isFinite) },
            y: { scale: 'y', values: source.map((d) => d.modelId) },
        },
        render: ({ scales, theme }) => {
            const resolvedX = scales.x;
            const resolvedY = scales.y;
            if (!resolvedX || !resolvedY) return { nodes: [] };

            const totalBandwidth = resolvedY.bandwidth || 0;
            const subBand =
                totalBandwidth > 0 && options.planDomain && options.planDomain.length > 0
                    ? scaleBand<string>()
                          .domain([...options.planDomain])
                          .range([0, totalBandwidth])
                          .paddingInner(0.1)
                          .paddingOuter(0)
                    : null;

            const nodes: SceneLabel[] = [];
            for (const datum of source) {
                const label = options.text(datum);
                if (!label) continue;
                const x = resolvedX.map(options.x(datum));
                const yCenter = resolvedY.map(datum.modelId);
                if (!Number.isFinite(x) || !Number.isFinite(yCenter)) continue;

                const subOffset =
                    subBand && datum.planLabel ? (subBand(datum.planLabel) ?? 0) + subBand.bandwidth() / 2 : 0;
                const y = subBand ? yCenter - totalBandwidth / 2 + subOffset : yCenter;

                nodes.push({
                    kind: 'label',
                    key: `${options.id}:${datum.key}`,
                    x: x + dx,
                    y,
                    text: label,
                    anchor: 'start',
                    baseline: 'middle',
                    fontSize,
                    style: { fill: theme.muted || theme.foreground },
                });
            }

            return {
                nodes: [
                    {
                        kind: 'group',
                        key: options.id,
                        className: 'ts-chart__bar-labels',
                        ariaHidden: true,
                        children: nodes,
                    },
                ],
            };
        },
    }));
}

type ModelGroupBackgroundDatum = Pick<CreditBarDatum, 'key' | 'modelId'>;

/**
 * Alternating full-width bands behind each model's grouped bars, emitted as
 * the first mark so bars render on top. Non-interactive and aria-hidden.
 */
export function createModelGroupBackgroundMark(
    rows: readonly EnrichedModelRow[],
    _plans?: readonly PlanComparisonPlanMeta[],
) {
    const source: ModelGroupBackgroundDatum[] = rows.map((row) => ({
        key: row.model.id,
        modelId: row.model.id,
    }));
    // Typed as CreditBarDatum so defineChart unifies the mark datum type with
    // the bar/tip marks; rendering only reads modelId from the closure source.
    return createMark<CreditBarDatum, number, string>(() => ({
        id: 'model-group-background',
        channels: {
            y: { scale: 'y', values: source.map((d) => d.modelId) },
        },
        render: ({ scales, theme, chart }) => {
            const resolvedY = scales.y;
            if (!resolvedY) return { nodes: [] };

            const left = chart.x;
            const width = chart.width;
            const bandwidth = resolvedY.bandwidth || 0;

            const nodes: SceneRect[] = [];
            source.forEach((datum, index) => {
                const center = resolvedY.map(datum.modelId);
                if (!Number.isFinite(center)) return;
                const inset = 2;
                nodes.push({
                    kind: 'rect',
                    key: `model-group-background:${datum.modelId}`,
                    x: left,
                    y: center - bandwidth / 2 + inset,
                    width,
                    height: Math.max(bandwidth - inset * 2, 0),
                    style: { fill: theme.muted, fillOpacity: index % 2 === 0 ? 0.05 : 0.11 },
                });
            });

            return {
                nodes: [
                    {
                        kind: 'group',
                        key: 'model-group-background',
                        className: 'ts-chart__model-group-background',
                        ariaHidden: true,
                        children: nodes,
                    },
                ],
            };
        },
    }));
}

export function buildModelTooltipConfig<TDatum extends { planId: string; row: EnrichedModelRow }>(
    plans: readonly PlanComparisonPlanMeta[],
) {
    return {
        use: tooltip,
        portal,
        anchor: 'group-center' as const,
        placement: ['right', 'left', 'top', 'bottom'] as ['right', 'left', 'top', 'bottom'],
        sort: 'color-domain' as const,
        motion: { type: 'tween' as const, duration: 120, easing: 'ease-out' as const },
        content: (points: readonly ChartPoint<TDatum>[], context: ChartTooltipContentContext) =>
            buildModelTooltipContent(points, context, plans),
    };
}

export function buildPlanColorConfig(plans: readonly PlanComparisonPlanMeta[]) {
    return {
        domain: plans.map((plan) => plan.label),
        range: plans.map((plan) => plan.color),
        legend: colorLegend({
            placement: 'top' as const,
            items: colorLegendItems({ justify: 'center', gap: 16, rowGap: 6 }),
        }),
    };
}

export function buildModelTooltipContent<TDatum extends { planId: string; row: EnrichedModelRow }>(
    points: readonly ChartPoint<TDatum>[],
    context: ChartTooltipContentContext,
    plans: readonly PlanComparisonPlanMeta[],
    options?: ModelInfoOptions,
): ModelTooltipContent {
    const first = points[0];
    if (!first) return { title: '', rows: [] };

    const row = first.datum.row;
    const activeDatum = context.primaryPoint?.datum as TDatum | undefined;
    const activePlanId = activeDatum?.planId;

    const fundingRows: ChartTooltipRow[] = fundingWithPlans(row, [...plans]).map((field) => ({
        label: field.label,
        value: field.value,
        color: field.plan.color,
        active: activePlanId === field.plan.planId,
    }));

    // Prices belong to the active plan's provider; without an active plan fall
    // back to the row's preferred pricing. A provider with no pricing row for
    // this model shows no prices rather than another provider's.
    const activePlan = activePlanId ? plans.find((plan) => plan.planId === activePlanId) : undefined;
    const activePair = activePlan ? row.pricingByProvider[activePlan.providerId] : undefined;
    const pricing = activePlan ? (activePair?.standard ?? null) : row.pricing;
    const peakPricing = activePlan ? (activePair?.peak ?? null) : row.peakPricing;
    const pair = activePlan
        ? activePair
        : { standard: row.pricing, peak: row.peakPricing, offPeak: row.offPeakPricing };
    const timeRates = resolveTimeOfDayRates(pair);

    const specRows: ChartTooltipRow[] = modelInfoFields(row.model, pricing, peakPricing, timeRates, options).map(
        (field) => ({
            label: field.label,
            value: field.value,
            active: field.active ?? false,
        }),
    );

    return {
        title: row.label,
        rows: [...fundingRows, ...specRows],
        model: row.model,
        pricing,
        peakPricing,
        timeRates,
    };
}
