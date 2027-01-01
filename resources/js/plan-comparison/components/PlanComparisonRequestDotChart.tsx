import { useMemo } from 'react';
import { scaleLog, scaleSqrt } from 'd3-scale';
import { defineChart, dot } from '@tanstack/charts';
import { scalePoint } from '@tanstack/charts/scales/point';
import {
    buildLabelMap,
    buildModelTooltipConfig,
    buildModelYAxis,
    buildPlanColorConfig,
    buildRequestDotData,
    computeDotChartHeight,
    computeLogTickValues,
    computeSafeLogDomain,
} from '../chart-shared';
import type { RequestDotDatum } from '../chart-shared';
import type { EnrichedModelRow } from '../normalize';
import type { PlanComparisonPlanMeta } from '../plan-colors';
import { PlanComparisonChartSection } from './PlanComparisonChartSection';

interface PlanComparisonRequestDotChartProps {
    rows: EnrichedModelRow[];
    noRequest: string[];
    plans: PlanComparisonPlanMeta[];
}

export function createRequestDotChartDefinition(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
) {
    const data = buildRequestDotData(rows, plans);
    const labelById = buildLabelMap(rows);
    const yDomain = rows.map((row) => row.model.id);
    const logScale = scaleLog().domain(computeSafeLogDomain(data)).nice();
    const niceDomain = logScale.domain() as [number, number];
    let maxCredit = 0;
    for (const point of data) {
        if (point.credit > maxCredit) maxCredit = point.credit;
    }
    const safeMaxCredit = maxCredit > 0 ? maxCredit : 1;
    const maxRadius = Math.max(4, Math.min(11, Math.sqrt(safeMaxCredit) * 1.15));

    return defineChart({
        keyboard: true,
        focus: 'group-y',
        maxFocusDistance: 0,
        tooltip: buildModelTooltipConfig<RequestDotDatum>(plans),
        chart: ({ width }) => ({
            marks: [
                dot(data, {
                    id: 'request-dots',
                    key: 'key',
                    x: 'request',
                    y: 'modelId',
                    z: 'planLabel',
                    color: 'planLabel',
                    r: 'credit',
                    rScale: {
                        scale: () => scaleSqrt().domain([0, safeMaxCredit]).range([3, maxRadius]),
                    },
                    fillOpacity: 0.78,
                    stroke: 'currentColor',
                    strokeOpacity: 0.28,
                    strokeWidth: 0.75,
                }),
            ],
            scales: {
                x: {
                    scale: logScale,
                    grid: true,
                    axis: {
                        line: false,
                        ticks: {
                            size: 0,
                            padding: 8,
                            values: computeLogTickValues(niceDomain, width < 480 ? 4 : 6),
                            format: (value: number) => Number(value).toLocaleString('en-US'),
                        },
                    },
                },
                y: {
                    scale: () => scalePoint<string>().domain(yDomain).padding(0.5),
                    grid: true,
                    axis: buildModelYAxis(labelById),
                },
            },
            color: buildPlanColorConfig(plans),
        }),
    });
}

export function PlanComparisonRequestDotChart({ rows, noRequest, plans }: PlanComparisonRequestDotChartProps) {
    const hasDots = useMemo(() => rows.length > 0 && buildRequestDotData(rows, plans).length > 0, [rows, plans]);
    const definition = useMemo(() => createRequestDotChartDefinition(rows, plans), [rows, plans]);
    const height = useMemo(() => computeDotChartHeight(rows.length, plans.length), [rows.length, plans.length]);

    return (
        <PlanComparisonChartSection
            title="2. Requests per month vs value"
            description="Est. requests/mo at off-peak max (log) · size = credit limit"
            idPrefix="pc-request-dot"
            hasData={hasDots}
            definition={definition}
            height={height}
            ariaLabel={`Scatter chart: ${rows.length} models and ${plans.length} plans. Horizontal position is the off-peak-maximum estimated monthly requests on a log scale, dot size is the credit a plan funds on that model; select a dot for exact values.`}
            footerNote={
                noRequest.length > 0
                    ? `Left out of this chart because no request count is published: ${noRequest.join(', ')}.`
                    : undefined
            }
            emptyMessage={
                noRequest.length > 0
                    ? 'No selected plan publishes a native request count for the matching models. Switch the estimate profile or choose plans with request estimates.'
                    : undefined
            }
        />
    );
}
