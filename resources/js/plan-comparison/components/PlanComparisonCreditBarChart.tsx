import { useMemo } from 'react';
import { barX, defineChart, group } from '@tanstack/charts';
import { scaleBand } from '@tanstack/charts/scales/band';
import { scaleLinear } from '@tanstack/charts/scales/linear';
import {
    buildCreditBarData,
    buildLabelMap,
    buildModelTooltipConfig,
    buildModelYAxis,
    buildPlanColorConfig,
    computeBarChartHeight,
} from '../chart-shared';
import type { CreditBarDatum } from '../chart-shared';
import { formatUsd } from '../format-usd';
import type { EnrichedModelRow } from '../normalize';
import type { PlanComparisonPlanMeta } from '../plan-colors';
import { PlanComparisonChartSection } from './PlanComparisonChartSection';

interface PlanComparisonCreditBarChartProps {
    rows: EnrichedModelRow[];
    skipped: string[];
    plans: PlanComparisonPlanMeta[];
}

export function createCreditBarChartDefinition(
    rows: readonly EnrichedModelRow[],
    plans: readonly PlanComparisonPlanMeta[],
) {
    const data = buildCreditBarData(rows, plans);
    const labelById = buildLabelMap(rows);
    const yDomain = rows.map((row) => row.model.id);
    const planDomain = plans.map((plan) => plan.label);

    return defineChart({
        keyboard: true,
        focus: 'group-y',
        maxFocusDistance: 0,
        tooltip: buildModelTooltipConfig<CreditBarDatum>(plans),
        chart: ({ width }) => ({
            marks: [
                barX(data, {
                    id: 'credit-bars',
                    key: 'key',
                    x: 'credit',
                    y: 'modelId',
                    color: 'planLabel',
                    layout: group({
                        scale: scaleBand<string>().domain(planDomain).paddingInner(0.12),
                    }),
                    inset: 1,
                    radius: 3,
                }),
            ],
            scales: {
                x: {
                    scale: scaleLinear,
                    nice: true,
                    grid: true,
                    axis: {
                        ticks: {
                            count: width < 480 ? 4 : 6,
                            format: (value: number) => formatUsd(value),
                        },
                    },
                },
                y: {
                    scale: () => scaleBand<string>().domain(yDomain).paddingInner(0.18).paddingOuter(0.08),
                    axis: buildModelYAxis(labelById),
                },
            },
            color: buildPlanColorConfig(plans),
        }),
    });
}

export function PlanComparisonCreditBarChart({ rows, skipped, plans }: PlanComparisonCreditBarChartProps) {
    const hasBars = useMemo(() => rows.length > 0 && buildCreditBarData(rows, plans).length > 0, [rows, plans]);
    const definition = useMemo(() => createCreditBarChartDefinition(rows, plans), [rows, plans]);
    const height = useMemo(() => computeBarChartHeight(rows.length, plans.length), [rows.length, plans.length]);

    return (
        <PlanComparisonChartSection
            title="1. Monthly value per model"
            description="Credit limit funded per month ($)"
            idPrefix="pc-credit-bar"
            hasData={hasBars}
            definition={definition}
            height={height}
            ariaLabel={`Bar chart: ${rows.length} models and ${plans.length} plans. Each bar is the usage value a plan funds on that model per month; select a bar for exact values.`}
            footerNote={skipped.length > 0 ? `No plan funds: ${skipped.join(', ')}.` : undefined}
        />
    );
}
