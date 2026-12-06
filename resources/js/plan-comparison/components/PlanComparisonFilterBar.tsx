import { DEFAULT_INTEL_THRESHOLD, DEFAULT_OLD_BEFORE } from '../normalize';
import { SORT_OPTIONS } from '../sort';
import type { SortOptionId } from '../sort';

interface PlanComparisonFilterBarProps {
    sortOption: SortOptionId;
    onSortOptionChange: (value: SortOptionId) => void;
    hideOldModels: boolean;
    onHideOldModelsChange: (value: boolean) => void;
    oldBefore: string;
    onOldBeforeChange: (value: string) => void;
    hideLowIntel: boolean;
    onHideLowIntelChange: (value: boolean) => void;
    intelThreshold: number;
    onIntelThresholdChange: (value: number) => void;
}

const SORT_LABELS: Record<SortOptionId, string> = {
    newest: 'Newest',
    oldest: 'Oldest',
    'name-asc': 'Name A→Z',
    'name-desc': 'Name Z→A',
    'context-desc': 'Largest context',
    'intelligence-desc': 'Most intelligent',
    cheapest: 'Cheapest',
    priciest: 'Priciest',
};

const SORT_ITEMS = (Object.keys(SORT_OPTIONS) as SortOptionId[]).map((id) => ({
    id,
    label: SORT_LABELS[id],
}));

export function PlanComparisonFilterBar({
    sortOption,
    onSortOptionChange,
    hideOldModels,
    onHideOldModelsChange,
    oldBefore,
    onOldBeforeChange,
    hideLowIntel,
    onHideLowIntelChange,
    intelThreshold,
    onIntelThresholdChange,
}: PlanComparisonFilterBarProps) {
    return (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 shadow-xs dark:border-zinc-800 dark:bg-zinc-900">
            <label className="flex items-center gap-2 text-xs font-medium text-slate-600 dark:text-zinc-300">
                <span>Sort</span>
                <select
                    value={sortOption}
                    onChange={(e) => onSortOptionChange(e.target.value as SortOptionId)}
                    className="w-40 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs text-slate-900 shadow-xs focus:border-emerald-500 focus:outline-none dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-100"
                >
                    {SORT_ITEMS.map((item) => (
                        <option key={item.id} value={item.id}>
                            {item.label}
                        </option>
                    ))}
                </select>
            </label>

            <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-zinc-300">
                <input
                    type="checkbox"
                    checked={hideOldModels}
                    onChange={(e) => onHideOldModelsChange(e.target.checked)}
                    className="size-3.5 cursor-pointer rounded border-slate-300 accent-emerald-600 dark:border-zinc-700"
                />
                <span>Released ≥</span>
                <input
                    type="date"
                    value={oldBefore}
                    aria-label="Release cutoff date"
                    onChange={(e) => onOldBeforeChange(e.target.value || DEFAULT_OLD_BEFORE)}
                    className="w-32 shrink-0 rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-900 shadow-xs focus:border-emerald-500 focus:outline-none dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-100"
                />
            </label>

            <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-zinc-300">
                <input
                    type="checkbox"
                    checked={hideLowIntel}
                    onChange={(e) => onHideLowIntelChange(e.target.checked)}
                    className="size-3.5 cursor-pointer rounded border-slate-300 accent-emerald-600 dark:border-zinc-700"
                />
                <span>Intel ≥</span>
                <input
                    type="number"
                    min={0}
                    value={intelThreshold}
                    aria-label="Lowest Intelligence Index to keep"
                    onChange={(e) => {
                        const raw = e.target.value;
                        const n = Number(raw);
                        onIntelThresholdChange(raw === '' || Number.isNaN(n) ? DEFAULT_INTEL_THRESHOLD : n);
                    }}
                    className="w-16 shrink-0 rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-900 shadow-xs focus:border-emerald-500 focus:outline-none dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-100"
                />
            </label>
        </div>
    );
}
