import { useMemo } from 'react';
import { scaleLog, scaleLinear } from 'd3-scale';
import type { ScaleLinear, ScaleLogarithmic } from 'd3-scale';
import { barX, defineChart, group } from '@tanstack/charts';
import { scaleBand } from '@tanstack/charts/scales/band';
import {
    buildCreditBarData,
    buildLabelMap,
    buildModelTooltipConfig,
    buildModelYAxis,
    buildPlanColorConfig,
    buildRequestDotData,
    computeBarChartHeight,
    computeLogTickValues,
    computeSafeLogDomain,
    createBarTipLabelMark,
    createModelGroupBackgroundMark,
    creditBarCeiling,
    creditBarFloor,
    creditBarTotal,
    formatCompactRequests,
    isBoostedDatum,
    isSplitQuotaDatum,
    isSplitRequestDatum,
    requestBarCeiling,
    requestBarFloor,
    requestBarTotal,
} from '../chart-shared';
import type { CreditBarDatum, RequestDotDatum } from '../chart-shared';
import { formatUsd } from '../format-usd';
import type { EnrichedModelRow } from '../normalize';
import type { PlanComparisonPlanMeta } from '../plan-colors';
import { PlanComparisonChartSection } from './PlanComparisonChartSection';

export type CreditBarMetric = 'credit' | 'requests';

interface PlanComparisonCreditBarChartProps {
    rows: EnrichedModelRow[];
    skipped: string[];
    noRequest?: string[];
    plans: PlanComparisonPlanMeta[];
    metric: CreditBarMetric;
    onMetricChange: (metric: CreditBarMetric) => void;
}

type MetricScale = ScaleLinear<number, number> | ScaleLogarithmic<number, number>;

interface MetricConfig {
    markId: string;
    boostMarkId: string;
    offPeakMarkId: string;
    labelMarkId: string;
    data: CreditBarDatum[];
    xScale: (width: number) => MetricScale;
    baseX1: (datum: CreditBarDatum) => number;
    baseX2: (datum: CreditBarDatum) => number;
    offPeakX1: (datum: CreditBarDatum) => number;
    offPeakX2: (datum: CreditBarDatum) => number;
    boostX1: (datum: CreditBarDatum) => number;
    boostX2: (datum: CreditBarDatum) => number;
    valueOf: (datum: CreditBarDatum) => number;
    tipText: (datum: CreditBarDatum) => string | null;
    isSplitDatum: (datum: CreditBarDatum) => boolean;
    ticks: (width: number) => {
        values?: number[];
        count?: number;
        format: (value: number) => string;
    };
}

function buildMetricConfig(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
    metric: CreditBarMetric,
): MetricConfig {
    if (metric === 'requests') {
        const data = buildRequestDotData(rows, plans);
        const asRequest = (datum: CreditBarDatum): RequestDotDatum => datum as RequestDotDatum;
        const domainPoints = data.flatMap((datum) => [
            { request: requestBarFloor(datum) },
            { request: requestBarCeiling(datum) },
            { request: requestBarTotal(datum) },
        ]);
        const rawLog = scaleLog().domain(computeSafeLogDomain(domainPoints)).nice();
        const [niceMin, niceMax] = rawLog.domain() as [number, number];
        const ratio = Math.max(2, niceMax / niceMin);
        const barBase = niceMin / Math.pow(ratio, 0.08);
        return {
            markId: 'request-bars',
            boostMarkId: 'request-bar-boost',
            offPeakMarkId: 'request-bar-offpeak',
            labelMarkId: 'request-bar-labels',
            data,
            xScale: (width: number) =>
                scaleLog().domain([barBase, niceMax * Math.pow(ratio, width < 480 ? 0.28 : 0.18)]),
            baseX1: () => barBase,
            baseX2: (datum: CreditBarDatum) => requestBarFloor(asRequest(datum)),
            offPeakX1: (datum: CreditBarDatum) => requestBarFloor(asRequest(datum)),
            offPeakX2: (datum: CreditBarDatum) => requestBarCeiling(asRequest(datum)),
            boostX1: (datum: CreditBarDatum) => requestBarCeiling(asRequest(datum)),
            boostX2: (datum: CreditBarDatum) => requestBarTotal(asRequest(datum)),
            valueOf: (datum: CreditBarDatum) => requestBarTotal(asRequest(datum)),
            tipText: (datum: CreditBarDatum) => formatCompactRequests(requestBarTotal(asRequest(datum))),
            isSplitDatum: (datum: CreditBarDatum) => isSplitRequestDatum(asRequest(datum)),
            ticks: (width: number) => ({
                values: computeLogTickValues([niceMin, niceMax], width < 480 ? 4 : 6),
                format: (value: number) => Number(value).toLocaleString('en-US'),
            }),
        };
    }

    const data = buildCreditBarData(rows, plans);
    let maxCredit = 0;
    for (const datum of data) {
        // Domain must cover boosted totals or bonus segments clip at the plot edge.
        const total = creditBarTotal(datum);
        if (total > maxCredit) maxCredit = total;
    }
    // Room for the tip label beside the longest bar, expressed in data units:
    // ~42px of label + 6px gap, converted with the plot width the axis will get.
    const labelHeadroom = (width: number) => ((width < 480 ? 42 : 46) / Math.max(width, 1)) * (maxCredit || 10);
    return {
        markId: 'credit-bars',
        boostMarkId: 'credit-bar-boost',
        offPeakMarkId: 'credit-bar-offpeak',
        labelMarkId: 'credit-bar-labels',
        data,
        xScale: (width: number) =>
            scaleLinear()
                .domain([0, maxCredit > 0 ? maxCredit + labelHeadroom(width) : 10])
                .nice(),
        baseX1: () => 0,
        baseX2: (datum: CreditBarDatum) => creditBarFloor(datum),
        offPeakX1: (datum: CreditBarDatum) => creditBarFloor(datum),
        offPeakX2: (datum: CreditBarDatum) => creditBarCeiling(datum),
        boostX1: (datum: CreditBarDatum) => creditBarCeiling(datum),
        boostX2: (datum: CreditBarDatum) => creditBarTotal(datum),
        valueOf: (datum: CreditBarDatum) => creditBarTotal(datum),
        tipText: (datum: CreditBarDatum) => formatUsd(creditBarTotal(datum)),
        isSplitDatum: (datum: CreditBarDatum) => isSplitQuotaDatum(datum),
        ticks: (width: number) => ({
            count: width < 480 ? 4 : 6,
            format: (value: number) => formatUsd(value),
        }),
    };
}

export function createCreditBarChartDefinition(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
    metric: CreditBarMetric = 'credit',
) {
    const labelById = buildLabelMap(rows);
    const yDomain = rows.map((row) => row.model.id);
    const planDomain = plans.map((plan) => plan.label);
    const makeGroupScale = () => scaleBand<string>().domain(planDomain).paddingInner(0.1).paddingOuter(0);
    const cfg = buildMetricConfig(rows, plans, metric);
    const barRows: CreditBarDatum[] = cfg.data;
    const offPeakRows: CreditBarDatum[] = barRows
        .filter(cfg.isSplitDatum)
        .map((datum) => ({ ...datum, key: `${datum.key}:offpeak` }));
    const boostRows: CreditBarDatum[] = barRows
        .filter(isBoostedDatum)
        .map((datum) => ({ ...datum, key: `${datum.key}:boost` }));

    return defineChart({
        keyboard: true,
        focus: 'group-y',
        maxFocusDistance: 0,
        tooltip: buildModelTooltipConfig<CreditBarDatum>(plans),
        chart: ({ width }) => ({
            marks: [
                createModelGroupBackgroundMark(rows, plans),
                barX(barRows, {
                    id: cfg.markId,
                    key: 'key',
                    x1: cfg.baseX1,
                    x2: cfg.baseX2,
                    y: 'modelId',
                    color: 'planLabel',
                    layout: group({ scale: makeGroupScale() }),
                    // Square corners at split/boost junctions keep stacked segments seamless.
                    radius: (datum: CreditBarDatum) =>
                        isBoostedDatum(datum) || cfg.isSplitDatum(datum) ? [4, 0, 0, 4] : 4,
                }),
                ...(offPeakRows.length > 0
                    ? [
                          barX(offPeakRows, {
                              id: cfg.offPeakMarkId,
                              key: 'key',
                              x1: cfg.offPeakX1,
                              x2: cfg.offPeakX2,
                              y: 'modelId',
                              color: 'planLabel',
                              layout: group({ scale: makeGroupScale() }),
                              radius: (datum: CreditBarDatum) => (isBoostedDatum(datum) ? [0, 0, 0, 0] : [0, 4, 4, 0]),
                              fillOpacity: 0.35,
                              stroke: 'currentColor',
                              strokeOpacity: 0.55,
                              strokeWidth: 1,
                              strokeDasharray: '3 3',
                          }),
                      ]
                    : []),
                ...(boostRows.length > 0
                    ? [
                          barX(boostRows, {
                              id: cfg.boostMarkId,
                              key: 'key',
                              x1: cfg.boostX1,
                              x2: cfg.boostX2,
                              y: 'modelId',
                              color: 'planLabel',
                              layout: group({ scale: makeGroupScale() }),
                              radius: [0, 4, 4, 0],
                              fillOpacity: 0.45,
                          }),
                      ]
                    : []),
                createBarTipLabelMark(barRows, {
                    id: cfg.labelMarkId,
                    x: cfg.valueOf,
                    text: cfg.tipText,
                    planDomain,
                }),
            ],
            scales: {
                x: {
                    scale: cfg.xScale(width),
                    grid: true,
                    axis: {
                        line: false,
                        ticks: {
                            size: 0,
                            padding: 8,
                            ...cfg.ticks(width),
                        },
                    },
                },
                y: {
                    scale: () => scaleBand<string>().domain(yDomain).paddingInner(0.24).paddingOuter(0.12),
                    axis: buildModelYAxis(labelById),
                },
            },
            color: buildPlanColorConfig(plans),
        }),
    });
}

export function PlanComparisonCreditBarChart({
    rows,
    skipped,
    noRequest = [],
    plans,
    metric,
    onMetricChange,
}: PlanComparisonCreditBarChartProps) {
    const { hasBars, hasSplit, hasBoosted } = useMemo(() => {
        if (rows.length === 0) return { hasBars: false, hasSplit: false, hasBoosted: false };
        if (metric === 'credit') {
            const data = buildCreditBarData(rows, plans);
            return {
                hasBars: data.length > 0,
                hasSplit: data.some(isSplitQuotaDatum),
                hasBoosted: data.some(isBoostedDatum),
            };
        }
        const data = buildRequestDotData(rows, plans);
        return {
            hasBars: data.length > 0,
            hasSplit: data.some((datum) => isSplitRequestDatum(datum)),
            hasBoosted: data.some(isBoostedDatum),
        };
    }, [rows, plans, metric]);
    const definition = useMemo(() => createCreditBarChartDefinition(rows, plans, metric), [rows, plans, metric]);
    const height = useMemo(() => computeBarChartHeight(rows.length, plans.length), [rows.length, plans.length]);

    const footerParts: string[] = [];
    if (hasSplit) footerParts.push('Solid = peak-floor; lighter = off-peak ceiling.');
    if (hasBoosted) footerParts.push('Stacked segment = active model deal.');
    if (skipped.length > 0) footerParts.push(`No plan funds: ${skipped.join(', ')}.`);
    if (metric === 'requests' && noRequest.length > 0) {
        footerParts.push(`No request count published: ${noRequest.join(', ')}.`);
    }

    const headerAction = (
        <div
            role="group"
            aria-label="Chart 1 metric"
            className="inline-flex rounded-lg border border-slate-200 bg-slate-100 p-0.5 text-xs dark:border-zinc-700 dark:bg-zinc-800"
        >
            <button
                type="button"
                aria-pressed={metric === 'credit'}
                onClick={() => onMetricChange('credit')}
                className={`cursor-pointer whitespace-nowrap rounded-md px-2.5 py-1 font-medium transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-slate-500 ${
                    metric === 'credit'
                        ? 'bg-white text-slate-900 shadow-xs dark:bg-zinc-900 dark:text-zinc-50'
                        : 'text-slate-600 hover:text-slate-900 dark:text-zinc-400 dark:hover:text-zinc-200'
                }`}
            >
                Credit ($)
            </button>
            <button
                type="button"
                aria-pressed={metric === 'requests'}
                onClick={() => onMetricChange('requests')}
                className={`cursor-pointer whitespace-nowrap rounded-md px-2.5 py-1 font-medium transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-slate-500 ${
                    metric === 'requests'
                        ? 'bg-white text-slate-900 shadow-xs dark:bg-zinc-900 dark:text-zinc-50'
                        : 'text-slate-600 hover:text-slate-900 dark:text-zinc-400 dark:hover:text-zinc-200'
                }`}
            >
                Requests / mo
            </button>
        </div>
    );

    return (
        <PlanComparisonChartSection
            title={metric === 'credit' ? '1. Monthly value per model' : '1. Monthly requests per model'}
            description={
                metric === 'credit' ? 'Credit limit funded per month ($)' : 'Est. requests/mo funded per plan (log)'
            }
            idPrefix="pc-credit-bar"
            hasData={hasBars}
            definition={definition}
            height={height}
            headerAction={headerAction}
            ariaLabel={
                metric === 'credit'
                    ? `Bar chart: ${rows.length} models and ${plans.length} plans. Each bar shows the monthly credit limit in USD a plan funds on that model, with a stacked deal segment when boosted; select a bar for exact values.`
                    : `Bar chart: ${rows.length} models and ${plans.length} plans. Each bar shows estimated monthly requests a plan funds on that model on a log scale: a solid peak-floor segment, a lighter dashed off-peak segment, and a stacked deal segment when boosted; select a bar for exact values.`
            }
            footerNote={footerParts.length > 0 ? footerParts.join(' ') : undefined}
            emptyMessage={
                metric === 'requests' && rows.length > 0
                    ? 'No request count is published for these plans and models. Switch to Credit ($) or choose plans with native request estimates.'
                    : undefined
            }
        />
    );
}
