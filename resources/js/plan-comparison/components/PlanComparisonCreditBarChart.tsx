import { useMemo } from 'react';
import { scaleLog } from 'd3-scale';
import { barX, defineChart, group } from '@tanstack/charts';
import { scaleBand } from '@tanstack/charts/scales/band';
import { scaleLinear } from '@tanstack/charts/scales/linear';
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
    creditBarTotal,
    formatCompactRequests,
    isBoostedDatum,
} from '../chart-shared';
import type { CreditBarDatum } from '../chart-shared';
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

function buildMetricConfig(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
    metric: CreditBarMetric,
) {
    if (metric === 'requests') {
        const data = buildRequestDotData(rows, plans);
        const rawLog = scaleLog().domain(computeSafeLogDomain(data)).nice();
        const [niceMin, niceMax] = rawLog.domain() as [number, number];
        const ratio = Math.max(2, niceMax / niceMin);
        const barBase = niceMin / Math.pow(ratio, 0.08);
        return {
            markId: 'request-bars',
            boostMarkId: 'request-bar-boost',
            labelMarkId: 'request-bar-labels',
            data,
            xScale: (width: number) =>
                scaleLog().domain([barBase, niceMax * Math.pow(ratio, width < 480 ? 0.28 : 0.18)]),
            baseX1: () => barBase,
            baseX2: (datum: CreditBarDatum) => datum.baseValue,
            bonusX1: (datum: CreditBarDatum) => datum.baseValue,
            valueOf: (datum: CreditBarDatum) => datum.row.funding[datum.planId]?.request ?? 0,
            bonusX2: (datum: CreditBarDatum) => datum.row.funding[datum.planId]?.request ?? 0,
            tipText: (datum: CreditBarDatum) => formatCompactRequests(datum.row.funding[datum.planId]?.request),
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
        labelMarkId: 'credit-bar-labels',
        data,
        xScale: (width: number) =>
            scaleLinear()
                .domain([0, maxCredit > 0 ? maxCredit + labelHeadroom(width) : 10])
                .nice(),
        baseX1: () => 0,
        baseX2: (datum: CreditBarDatum) => datum.credit,
        bonusX1: (datum: CreditBarDatum) => datum.credit,
        valueOf: (datum: CreditBarDatum) => creditBarTotal(datum),
        bonusX2: (datum: CreditBarDatum) => creditBarTotal(datum),
        tipText: (datum: CreditBarDatum) => formatUsd(creditBarTotal(datum)),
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
    const bonusRows: CreditBarDatum[] = barRows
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
                    // Square corners at the boost junction keep stacked segments seamless.
                    radius: (datum: CreditBarDatum) => (isBoostedDatum(datum) ? [4, 0, 0, 4] : 4),
                }),
                ...(bonusRows.length > 0
                    ? [
                          barX(bonusRows, {
                              id: cfg.boostMarkId,
                              key: 'key',
                              x1: cfg.bonusX1,
                              x2: cfg.bonusX2,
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
    const hasBars = useMemo(
        () =>
            rows.length > 0 &&
            (metric === 'credit'
                ? buildCreditBarData(rows, plans).length > 0
                : buildRequestDotData(rows, plans).length > 0),
        [rows, plans, metric],
    );
    const definition = useMemo(() => createCreditBarChartDefinition(rows, plans, metric), [rows, plans, metric]);
    const height = useMemo(() => computeBarChartHeight(rows.length, plans.length), [rows.length, plans.length]);

    const footerParts: string[] = [];
    const hasBoosted = rows.some((row) =>
        plans.some((plan) => isBoostedDatum(row.funding[plan.planId] ?? { boostMultiple: null })),
    );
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
            ariaLabel={`Bar chart: ${rows.length} models and ${plans.length} plans. Each bar is the ${
                metric === 'credit' ? 'usage value in USD' : 'estimated monthly requests on a log scale'
            } a plan funds on that model; select a bar for exact values.`}
            footerNote={footerParts.length > 0 ? footerParts.join(' ') : undefined}
        />
    );
}
