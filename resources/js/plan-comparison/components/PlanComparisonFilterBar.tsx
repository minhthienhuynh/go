import { DEFAULT_INTEL_THRESHOLD, DEFAULT_OLD_BEFORE } from '../normalize';
import type { EstimateProfile } from '../estimate-profile';
import type { SortOptionId } from '../sort';

interface PlanComparisonFilterBarProps {
    sortOption: SortOptionId;
    onSortOptionChange: (value: SortOptionId) => void;
    estimateProfile: EstimateProfile;
    onEstimateProfileChange: (value: EstimateProfile) => void;
    hideOldModels: boolean;
    onHideOldModelsChange: (value: boolean) => void;
    oldBefore: string;
    onOldBeforeChange: (value: string) => void;
    hideLowIntel: boolean;
    onHideLowIntelChange: (value: boolean) => void;
    intelThreshold: number;
    onIntelThresholdChange: (value: number) => void;
    searchQuery: string;
    onSearchQueryChange: (value: string) => void;
    onReset?: () => void;
}

export const VISIBLE_SORT_ITEMS = [
    { id: 'newest', label: 'Newest' },
    { id: 'oldest', label: 'Oldest' },
    { id: 'name-asc', label: 'Name A→Z' },
    { id: 'name-desc', label: 'Name Z→A' },
    { id: 'context-desc', label: 'Largest context' },
    { id: 'intelligence-desc', label: 'Most intelligent' },
] as const satisfies readonly { id: SortOptionId; label: string }[];

const LABEL_CLASS = 'text-base font-medium text-slate-600 dark:text-zinc-300';

const CHECK_LABEL_CLASS = 'flex items-center gap-1.5 text-base text-slate-700 dark:text-zinc-300';

const THRESHOLD_SIGN_CLASS = 'text-slate-400 dark:text-zinc-500';

const CONTROL_CLASS =
    'h-9 rounded-md border border-slate-300 bg-white text-base text-slate-900 outline-none transition focus-visible:border-emerald-500 focus-visible:ring-2 focus-visible:ring-emerald-500/20 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-100';

const CHECKBOX_CLASS =
    'size-4 shrink-0 cursor-pointer rounded-sm border-slate-300 text-emerald-600 accent-emerald-600 dark:border-zinc-600';

const RESET_CLASS =
    'h-9 cursor-pointer rounded-md px-2 text-base font-medium whitespace-nowrap text-slate-500 transition hover:bg-slate-100 hover:text-slate-700 focus-visible:ring-2 focus-visible:ring-emerald-500/30 focus-visible:outline-none dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-zinc-200';

const groupClass =
    'flex w-full shrink-0 items-center gap-2 border-slate-200 sm:w-auto dark:border-zinc-800 lg:border-r lg:pr-4 lg:last:border-r-0 lg:last:pr-0';

export function PlanComparisonFilterBar({
    sortOption,
    onSortOptionChange,
    estimateProfile,
    onEstimateProfileChange,
    hideOldModels,
    onHideOldModelsChange,
    oldBefore,
    onOldBeforeChange,
    hideLowIntel,
    onHideLowIntelChange,
    intelThreshold,
    onIntelThresholdChange,
    searchQuery,
    onSearchQueryChange,
    onReset,
}: PlanComparisonFilterBarProps) {
    return (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3 rounded-xl border border-slate-200 bg-white px-4 py-2.5 shadow-xs dark:border-zinc-800 dark:bg-zinc-900">
            <div className={groupClass}>
                <label htmlFor="pc-sort" className={LABEL_CLASS}>
                    Sort
                </label>
                <select
                    id="pc-sort"
                    value={sortOption}
                    onChange={(e) => onSortOptionChange(e.target.value as SortOptionId)}
                    className={`${CONTROL_CLASS} w-full sm:w-40 px-2`}
                >
                    {VISIBLE_SORT_ITEMS.map((item) => (
                        <option key={item.id} value={item.id}>
                            {item.label}
                        </option>
                    ))}
                </select>
            </div>

            <div className={groupClass}>
                <label htmlFor="pc-estimate-profile" className={LABEL_CLASS}>
                    Estimate
                </label>
                <select
                    id="pc-estimate-profile"
                    value={estimateProfile}
                    onChange={(e) => onEstimateProfileChange(e.target.value as EstimateProfile)}
                    className={`${CONTROL_CLASS} w-full px-2 sm:w-40`}
                >
                    <option value="native">Native</option>
                    <option value="opencode">OpenCode</option>
                    <option value="commandcode">Command Code</option>
                    <option value="openkodo">OpenKodo</option>
                    <option value="tokenharbor">Token Harbor</option>
                </select>
            </div>

            <div className={groupClass}>
                <input
                    id="pc-hide-old"
                    type="checkbox"
                    checked={hideOldModels}
                    onChange={(e) => onHideOldModelsChange(e.target.checked)}
                    className={CHECKBOX_CLASS}
                />
                <label htmlFor="pc-hide-old" className={CHECK_LABEL_CLASS}>
                    <span className="whitespace-nowrap">Released</span>
                    <span className={THRESHOLD_SIGN_CLASS}>≥</span>
                </label>
                <input
                    type="date"
                    value={oldBefore}
                    aria-label="Release cutoff date"
                    onChange={(e) => onOldBeforeChange(e.target.value || DEFAULT_OLD_BEFORE)}
                    className={`${CONTROL_CLASS} w-full px-2 [color-scheme:light] sm:w-[9.5rem] dark:[color-scheme:dark]`}
                />
            </div>

            <div className={groupClass}>
                <input
                    id="pc-hide-intel"
                    type="checkbox"
                    checked={hideLowIntel}
                    onChange={(e) => onHideLowIntelChange(e.target.checked)}
                    className={CHECKBOX_CLASS}
                />
                <label htmlFor="pc-hide-intel" className={CHECK_LABEL_CLASS}>
                    <span className="whitespace-nowrap">Intelligence</span>
                    <span className={THRESHOLD_SIGN_CLASS}>≥</span>
                </label>
                <input
                    type="number"
                    min={0}
                    inputMode="numeric"
                    value={intelThreshold}
                    aria-label="Lowest Intelligence Index to keep"
                    onChange={(e) => {
                        const raw = e.target.value;
                        const n = Number(raw);
                        onIntelThresholdChange(raw === '' || Number.isNaN(n) ? DEFAULT_INTEL_THRESHOLD : n);
                    }}
                    className={`${CONTROL_CLASS} w-full px-2 text-center tabular-nums sm:w-16`}
                />
            </div>

            <div className="flex w-full items-center gap-2 sm:w-auto md:ml-auto">
                <div className="relative flex w-full items-center sm:w-auto">
                    <svg
                        aria-hidden="true"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        className="pointer-events-none absolute left-2.5 size-4 text-slate-400 dark:text-zinc-500"
                    >
                        <circle cx="11" cy="11" r="7" />
                        <path d="m20 20-3.5-3.5" />
                    </svg>
                    <input
                        type="search"
                        value={searchQuery}
                        placeholder="Search models"
                        aria-label="Search models by name"
                        onChange={(e) => onSearchQueryChange(e.target.value)}
                        className={`${CONTROL_CLASS} w-full py-0 pr-2 pl-8 font-normal placeholder:text-slate-400 sm:w-48 dark:placeholder:text-zinc-500`}
                    />
                </div>

                {onReset && (
                    <button type="button" onClick={onReset} className={RESET_CLASS}>
                        Reset
                    </button>
                )}
            </div>
        </div>
    );
}
