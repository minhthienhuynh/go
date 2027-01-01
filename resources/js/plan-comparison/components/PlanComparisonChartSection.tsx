import { useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { RendererChart } from '@tanstack/charts/react/tooltip';
import type { ChartTooltipBodyRenderContext } from '@tanstack/charts/react/tooltip';
import type { ChartTooltipContent, ChartValue, DomChartDefinition } from '@tanstack/charts';
import { createChartMotionRenderer } from '../chart-shared';
import type { ModelTooltipContent } from '../chart-shared';
import { modelInfoFields } from '../model-info';

const TOOLTIP_CARD_CLASS =
    'w-max max-w-[min(24rem,calc(100vw-1.5rem))] rounded-xl border border-slate-200 bg-white/95 px-2.5 py-1.5 text-xs leading-snug text-slate-900 shadow-lg backdrop-blur-xs dark:border-zinc-700 dark:bg-zinc-900/95 dark:text-zinc-100';

type CapabilityKey = 'text' | 'vision' | 'reasoning';

const CAPABILITY_LABELS: Record<CapabilityKey, string> = {
    text: 'Text',
    vision: 'Vision',
    reasoning: 'Reasoning',
};

function renderCapabilityPaths(cap: CapabilityKey): ReactNode {
    switch (cap) {
        case 'text':
            return (
                <>
                    <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
                    <path d="M14 2v4a2 2 0 0 0 2 2h4" />
                    <path d="M12 13H8" />
                    <path d="M16 17H8" />
                </>
            );
        case 'vision':
            return (
                <>
                    <path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" />
                    <circle cx="12" cy="12" r="3" />
                </>
            );
        case 'reasoning':
            return (
                <>
                    <path d="M12 5a3 3 0 1 0-5.997.125 4 4 0 0 0-2.526 5.77 4 4 0 0 0 .556 6.588A4 4 0 1 0 12 18Z" />
                    <path d="M12 5a3 3 0 1 1 5.997.125 4 4 0 0 1 2.526 5.77 4 4 0 0 1-.556 6.588A4 4 0 1 1 12 18Z" />
                    <path d="M15 13a4.5 4.5 0 0 1-3-4 4.5 4.5 0 0 1-3 4" />
                    <path d="M17.599 6.5a3 3 0 0 0 .399-1.375" />
                    <path d="M6.003 5.125A3 3 0 0 0 6.401 6.5" />
                    <path d="M3.477 10.896a4 4 0 0 1 .585-.396" />
                    <path d="M19.938 10.5a4 4 0 0 1 .585.396" />
                    <path d="M6 18a4 4 0 0 1-1.967-.516" />
                    <path d="M19.967 17.484A4 4 0 0 1 18 18" />
                </>
            );
    }
}

function CapabilityIcons({ value }: { value: string }) {
    const caps = value
        .split(',')
        .map((entry) => entry.trim().toLowerCase())
        .filter((entry): entry is CapabilityKey => entry === 'text' || entry === 'vision' || entry === 'reasoning');
    if (caps.length === 0) return value;

    return (
        <span className="inline-flex items-center justify-end gap-2 text-slate-600 dark:text-zinc-300">
            {caps.map((cap) => {
                const label = CAPABILITY_LABELS[cap];
                return (
                    <span
                        key={cap}
                        title={label}
                        aria-label={label}
                        data-cap={cap}
                        className="inline-flex items-center"
                    >
                        <svg
                            aria-hidden="true"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            strokeWidth="1.75"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            className="size-3.5"
                        >
                            <title>{label}</title>
                            {renderCapabilityPaths(cap)}
                        </svg>
                    </span>
                );
            })}
        </span>
    );
}

function useNow(intervalMs = 30_000): Date {
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        let timeout: ReturnType<typeof setTimeout>;
        const schedule = () => {
            const delay = intervalMs - (Date.now() % intervalMs);
            timeout = setTimeout(() => {
                setNow(new Date());
                schedule();
            }, delay);
        };
        schedule();
        return () => clearTimeout(timeout);
    }, [intervalMs]);
    return now;
}

interface TooltipSpecRow {
    label: string;
    value: string;
    active?: boolean;
}

function ModelTooltipCard({ content, defaultBody }: { content: ChartTooltipContent; defaultBody: ReactNode }) {
    const now = useNow();
    const meta = content as ModelTooltipContent;
    const fundingRows = content.rows.filter((row) => Boolean(row.color));
    const specRows: TooltipSpecRow[] = meta.model
        ? modelInfoFields(meta.model, meta.pricing ?? null, meta.peakPricing ?? null, meta.timeRates ?? null, {
              now,
          })
        : content.rows.filter((row) => !row.color);

    if (fundingRows.length === 0 && specRows.length === 0 && !content.title) {
        return defaultBody;
    }

    return (
        <div className={TOOLTIP_CARD_CLASS}>
            {content.title && (
                <div className="mb-1.5 border-b border-slate-100 pb-1 text-[13px] font-semibold leading-snug text-slate-950 dark:border-zinc-800 dark:text-white">
                    {content.title}
                </div>
            )}

            {fundingRows.length > 0 && (
                <div
                    className={`space-y-0.5 ${specRows.length > 0 ? 'mb-1.5 border-b border-slate-100 pb-1.5 dark:border-zinc-800' : ''}`}
                >
                    <div className="space-y-0.5" aria-hidden="true">
                        {fundingRows.map((row) => (
                            <div
                                key={row.label}
                                data-active={String(row.active === true)}
                                className={`-mx-1.5 rounded-md px-1.5 py-0.5 ${
                                    row.active
                                        ? 'bg-slate-100 font-semibold text-slate-950 dark:bg-zinc-800 dark:text-white'
                                        : 'text-slate-700 dark:text-zinc-300'
                                }`}
                            >
                                <div className="grid grid-cols-[minmax(0,1fr)_3rem_minmax(0,1fr)] items-baseline gap-x-2">
                                    <span className="inline-flex min-w-0 items-center gap-1.5 whitespace-nowrap">
                                        <span
                                            aria-hidden="true"
                                            className="inline-block size-2.5 shrink-0 rounded-xs ring-1 ring-black/10 dark:ring-white/15"
                                            style={{ background: row.color }}
                                        />
                                        <span>{row.label}</span>
                                    </span>
                                    <span className="text-right tabular-nums whitespace-nowrap">
                                        {row.value.split(' · ')[0]}
                                    </span>
                                    <span className="text-right tabular-nums wrap-break-word">
                                        {row.value.split(' · ').slice(1).join(' · ')}
                                    </span>
                                </div>
                            </div>
                        ))}
                    </div>
                </div>
            )}

            {specRows.length > 0 && (
                <div className="space-y-0.5" aria-hidden="true">
                    {specRows.map((row) => (
                        <div
                            key={row.label}
                            data-active={String(row.active === true)}
                            className={`-mx-1.5 grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 rounded-md px-1.5 py-0.5 ${
                                row.active
                                    ? 'bg-slate-100 font-semibold text-slate-950 dark:bg-zinc-800 dark:text-white'
                                    : ''
                            }`}
                        >
                            <span
                                className={`shrink-0 whitespace-nowrap ${
                                    row.active ? '' : 'text-slate-500 dark:text-zinc-400'
                                }`}
                            >
                                {row.label}
                            </span>
                            <span
                                className={`inline-flex items-center justify-end text-right tabular-nums wrap-break-word ${
                                    row.active ? '' : 'font-medium text-slate-900 dark:text-zinc-100'
                                }`}
                            >
                                {row.label === 'Caps' ? <CapabilityIcons value={row.value} /> : row.value}
                            </span>
                        </div>
                    ))}
                </div>
            )}
        </div>
    );
}

export function renderModelTooltipBody<TDatum, TXValue extends ChartValue, TYValue extends ChartValue>({
    content,
    defaultBody,
}: ChartTooltipBodyRenderContext<TDatum, TXValue, TYValue>) {
    if (typeof content === 'string') {
        return <div className={TOOLTIP_CARD_CLASS}>{content}</div>;
    }

    return <ModelTooltipCard content={content} defaultBody={defaultBody} />;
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
    emptyMessage?: string;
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
    emptyMessage,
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
                            ariaDescription={footerNote}
                            renderTooltipBody={renderModelTooltipBody}
                        />
                    </div>
                ) : (
                    <p className="px-4 py-10 text-center text-sm text-slate-500 dark:text-zinc-400">
                        {emptyMessage ??
                            'No model matches these filters. Widen them above — the release cutoff or the Intelligence Index threshold — to bring models back.'}
                    </p>
                )}

                {footerNote && <p className="px-2 pt-3 text-[13px] text-slate-500 dark:text-zinc-400">{footerNote}</p>}
            </div>
        </section>
    );
}
