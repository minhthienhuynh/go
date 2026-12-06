import { useMemo } from 'react';
import type { ReactNode } from 'react';
import { RendererChart } from '@tanstack/charts/react/tooltip';
import type { ChartTooltipBodyRenderContext } from '@tanstack/charts/react/tooltip';
import type { ChartValue, DomChartDefinition } from '@tanstack/charts';
import { createChartMotionRenderer } from '../chart-shared';

const TOOLTIP_CARD_CLASS =
    'w-max max-w-[min(26rem,calc(100vw-1.5rem))] rounded-xl border border-slate-200 bg-white/95 px-3 py-2.5 text-xs leading-relaxed text-slate-900 shadow-lg backdrop-blur-xs dark:border-zinc-700 dark:bg-zinc-900/95 dark:text-zinc-100';

export function renderModelTooltipBody<TDatum, TXValue extends ChartValue, TYValue extends ChartValue>({
    content,
    defaultBody,
}: ChartTooltipBodyRenderContext<TDatum, TXValue, TYValue>) {
    if (typeof content === 'string') {
        return <div className={TOOLTIP_CARD_CLASS}>{content}</div>;
    }

    const fundingRows = content.rows.filter((row) => Boolean(row.color));
    const specRows = content.rows.filter((row) => !row.color);

    if (fundingRows.length === 0 && specRows.length === 0 && !content.title) {
        return defaultBody;
    }

    return (
        <div className={TOOLTIP_CARD_CLASS}>
            {content.title && (
                <div className="mb-2 border-b border-slate-100 pb-1.5 text-[13px] font-semibold leading-snug text-slate-950 dark:border-zinc-800 dark:text-white">
                    {content.title}
                </div>
            )}

            {fundingRows.length > 0 && (
                <div
                    className={`space-y-1 ${specRows.length > 0 ? 'mb-2 border-b border-slate-100 pb-2 dark:border-zinc-800' : ''}`}
                    aria-hidden="true"
                >
                    {fundingRows.map((row) => (
                        <div
                            key={row.label}
                            data-active={String(row.active === true)}
                            className={`-mx-1.5 grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-3 rounded-md px-1.5 py-0.5 ${
                                row.active
                                    ? 'bg-slate-100 font-semibold text-slate-950 dark:bg-zinc-800 dark:text-white'
                                    : 'text-slate-700 dark:text-zinc-300'
                            }`}
                        >
                            <span className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap">
                                <span
                                    aria-hidden="true"
                                    className="inline-block size-2.5 shrink-0 rounded-xs ring-1 ring-black/10 dark:ring-white/15"
                                    style={{ background: row.color }}
                                />
                                <span>{row.label}</span>
                            </span>
                            <span className="text-right tabular-nums wrap-break-word">{row.value}</span>
                        </div>
                    ))}
                </div>
            )}

            {specRows.length > 0 && (
                <div className="space-y-1" aria-hidden="true">
                    {specRows.map((row) => (
                        <div key={row.label} className="grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-4">
                            <span className="shrink-0 whitespace-nowrap text-slate-500 dark:text-zinc-400">
                                {row.label}
                            </span>
                            <span className="text-right font-medium text-slate-900 tabular-nums wrap-break-word dark:text-zinc-100">
                                {row.value}
                            </span>
                        </div>
                    ))}
                </div>
            )}
        </div>
    );
}

interface PlanComparisonChartSectionProps<
    TDatum,
    TXValue extends ChartValue = ChartValue,
    TYValue extends ChartValue = ChartValue,
> {
    title: string;
    description: string;
    idPrefix: string;
    hasData: boolean;
    definition: DomChartDefinition<TDatum, TXValue, TYValue>;
    height: number;
    ariaLabel: string;
    headerAction?: ReactNode;
    footerNote?: string;
}

export function PlanComparisonChartSection<
    TDatum,
    TXValue extends ChartValue = ChartValue,
    TYValue extends ChartValue = ChartValue,
>({
    title,
    description,
    idPrefix,
    hasData,
    definition,
    height,
    ariaLabel,
    headerAction,
    footerNote,
}: PlanComparisonChartSectionProps<TDatum, TXValue, TYValue>) {
    const renderer = useMemo(() => createChartMotionRenderer(), []);

    return (
        <section className="rounded-xl border border-slate-200 bg-white shadow-xs dark:border-zinc-800 dark:bg-zinc-900">
            <div className="flex flex-col gap-2 border-b border-slate-200 px-4 py-2.5 sm:min-h-[3.75rem] sm:flex-row sm:items-center sm:justify-between sm:gap-3 dark:border-zinc-800">
                <div className="min-w-0 space-y-0.5">
                    <h2 className="text-sm font-semibold leading-5 text-slate-900 dark:text-zinc-50">{title}</h2>
                    <p className="text-xs leading-4 text-slate-500 dark:text-zinc-400">{description}</p>
                </div>
                {headerAction && <div className="shrink-0 self-start sm:self-center">{headerAction}</div>}
            </div>

            <div className="px-2 py-2 sm:px-3">
                {hasData ? (
                    <div className="min-w-0 w-full text-slate-700 dark:text-zinc-300">
                        <RendererChart
                            idPrefix={idPrefix}
                            definition={definition}
                            renderer={renderer}
                            initialWidth={720}
                            height={height}
                            ariaLabel={ariaLabel}
                            renderTooltipBody={renderModelTooltipBody}
                        />
                    </div>
                ) : (
                    <p className="px-4 py-10 text-center text-sm text-slate-500 dark:text-zinc-400">
                        No model matches these filters. Widen them above — the release cutoff or the Intelligence Index
                        threshold — to bring models back.
                    </p>
                )}

                {footerNote && <p className="px-2 pt-3 text-[13px] text-slate-500 dark:text-zinc-400">{footerNote}</p>}
            </div>
        </section>
    );
}
