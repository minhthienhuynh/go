import { formatUsd } from '../format-usd';
import type { PlanCard, PlanSelection } from '../normalize';

interface PlanComparisonPlanCardsProps {
    planCards: PlanCard[];
    selection: PlanSelection;
    onToggle: (planId: string, selected: boolean) => void;
}

function compactSpecs(plan: PlanCard): string[] {
    const parts: string[] = [];
    if (plan.limitPercent?.['5h'] != null) parts.push(`5h ${plan.limitPercent['5h']}%`);
    if (plan.limitPercent?.weekly != null) parts.push(`Weekly ${plan.limitPercent.weekly}%`);
    if (plan.limitPercent?.monthly != null && plan.limitPercent.monthly !== 100) {
        parts.push(`Monthly ${plan.limitPercent.monthly}%`);
    }
    if (plan.creditRange) {
        parts.push(
            plan.creditRange.min === plan.creditRange.max
                ? formatUsd(plan.creditRange.min)
                : `${formatUsd(plan.creditRange.min)}–${formatUsd(plan.creditRange.max)}`,
        );
    }
    parts.push(`${plan.modelCount} models`);
    return parts;
}

export function PlanComparisonPlanCards({ planCards, selection, onToggle }: PlanComparisonPlanCardsProps) {
    return (
        // The page is capped at max-w-7xl, so four columns keep cards compact without wrapping plan names.
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {planCards.map((plan) => {
                const extraName = plan.name.toLowerCase() !== plan.label.toLowerCase() ? plan.name : '';
                const checked = selection[plan.id] !== false;
                const specs = compactSpecs(plan);

                return (
                    <label
                        key={plan.id}
                        className={`flex cursor-pointer select-none flex-col gap-1.5 rounded-xl border bg-white px-3.5 py-2.5 shadow-xs transition dark:bg-zinc-900 ${
                            checked
                                ? 'border-slate-200 hover:border-slate-300 dark:border-zinc-800 dark:hover:border-zinc-700'
                                : 'border-slate-200/70 opacity-65 hover:opacity-90 dark:border-zinc-800/70'
                        }`}
                    >
                        <div className="flex items-center justify-between gap-2">
                            <div className="flex min-w-0 items-baseline gap-2">
                                <span className="flex items-center gap-1.5 truncate text-sm font-semibold text-slate-900 dark:text-zinc-100">
                                    <span
                                        className="inline-block size-2.5 shrink-0 rounded-sm"
                                        style={{ background: plan.color }}
                                    />
                                    <span className="truncate">{plan.label}</span>
                                </span>
                                {extraName && (
                                    <span className="truncate text-xs font-normal text-slate-500 dark:text-zinc-400">
                                        ({extraName})
                                    </span>
                                )}
                            </div>

                            <div className="flex shrink-0 items-center gap-2">
                                <span className="text-base font-bold text-slate-900 dark:text-zinc-50">
                                    {formatUsd(plan.price)}
                                    <span className="text-xs font-normal text-slate-500 dark:text-zinc-400">/mo</span>
                                </span>
                                <input
                                    type="checkbox"
                                    checked={checked}
                                    aria-label={`Show ${plan.label} models in the charts`}
                                    onChange={(e) => onToggle(plan.id, e.target.checked)}
                                    className="size-4 cursor-pointer rounded border-slate-300 accent-emerald-600 dark:border-zinc-700"
                                />
                            </div>
                        </div>

                        <p className="text-xs text-slate-500 dark:text-zinc-400">{specs.join(' · ')}</p>
                    </label>
                );
            })}
        </div>
    );
}
