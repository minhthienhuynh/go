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
    formatCompactRequests,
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
            labelMarkId: 'request-bar-labels',
            data,
            xScale: (width: number) =>
                scaleLog().domain([barBase, niceMax * Math.pow(ratio, width < 480 ? 0.28 : 0.18)]),
            x1: () => barBase,
            valueOf: (datum: CreditBarDatum) => datum.row.funding[datum.planId]?.request ?? 0,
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
        if (datum.credit > maxCredit) maxCredit = datum.credit;
    }
    // Room for the tip label beside the longest bar, expressed in data units:
    // ~42px of label + 6px gap, converted with the plot width the axis will get.
    const labelHeadroom = (width: number) => ((width < 480 ? 42 : 46) / Math.max(width, 1)) * (maxCredit || 10);
    return {
        markId: 'credit-bars',
        labelMarkId: 'credit-bar-labels',
        data,
        xScale: (width: number) =>
            scaleLinear()
                .domain([0, maxCredit > 0 ? maxCredit + labelHeadroom(width) : 10])
                .nice(),
        x1: undefined,
        valueOf: (datum: CreditBarDatum) => datum.credit,
        tipText: (datum: CreditBarDatum) => formatUsd(datum.credit),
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
    const groupScale = scaleBand<string>().domain(planDomain).paddingInner(0.1).paddingOuter(0);
    const cfg = buildMetricConfig(rows, plans, metric);
    const barRows: CreditBarDatum[] = cfg.data;

    return defineChart({
        keyboard: true,
        focus: 'group-y',
        maxFocusDistance: 0,
        tooltip: buildModelTooltipConfig<CreditBarDatum>(plans),
        chart: ({ width }) => ({
            marks: [
                barX(barRows, {
                    id: cfg.markId,
                    key: 'key',
                    x: cfg.valueOf,
                    ...(cfg.x1 ? { x1: cfg.x1, x2: cfg.valueOf } : {}),
                    y: 'modelId',
                    color: 'planLabel',
                    layout: group({ scale: groupScale }),
                    radius: 4,
                }),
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
