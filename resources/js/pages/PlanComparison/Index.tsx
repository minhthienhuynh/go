import { Head } from '@inertiajs/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { PlanComparisonCreditBarChart } from '@/plan-comparison/components/PlanComparisonCreditBarChart';
import { PlanComparisonFilterBar } from '@/plan-comparison/components/PlanComparisonFilterBar';
import { PlanComparisonPlanCards } from '@/plan-comparison/components/PlanComparisonPlanCards';
import { PlanComparisonRequestDotChart } from '@/plan-comparison/components/PlanComparisonRequestDotChart';
import { defaultPlanSelection, modelMapRows, normalizePlanComparisonDatabase } from '@/plan-comparison/normalize';
import type { PlanSelection } from '@/plan-comparison/normalize';
import { ageText, fetchedLabel, resolveRefreshOutcome } from '@/plan-comparison/refresh';
import type { ParsedRefreshPayload, RefreshBanner } from '@/plan-comparison/refresh';
import { sortRows } from '@/plan-comparison/sort';
import type { SortOptionId } from '@/plan-comparison/sort';
import {
    applyThemeToDocument,
    detectSystemDark,
    persistTheme,
    readStoredTheme,
    resolveTheme,
} from '@/plan-comparison/theme';
import type { ThemeMode } from '@/plan-comparison/theme';
import type { PageProps, SyncResult } from '@/plan-comparison/types';
import {
    DEFAULT_VIEW_DEFAULTS,
    readStoredViewState,
    resolveViewState,
    writeStoredViewState,
} from '@/plan-comparison/view-state';
import type { ChartMetric } from '@/plan-comparison/view-state';
import type { EstimateProfile } from '@/plan-comparison/estimate-profile';
import { ensureZoomLock } from '@/plan-comparison/zoom-lock';

const STALE_AFTER_MS = 24 * 60 * 60 * 1000;

function ThemeIcon({ theme }: { theme: ThemeMode }) {
    return theme === 'dark' ? (
        <svg
            aria-hidden="true"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            className="size-3.5 text-amber-400"
        >
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2m-7.07-15.07 1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
        </svg>
    ) : (
        <svg
            aria-hidden="true"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            className="size-3.5 text-slate-500"
        >
            <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
        </svg>
    );
}

function readXsrfCookie(): string {
    if (typeof document === 'undefined') return '';
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match?.[1] ? decodeURIComponent(match[1]) : '';
}

export default function Index(initialProps: PageProps) {
    const [syncState, setSyncState] = useState<SyncResult>({
        database: initialProps.database,
        fetchedAt: initialProps.fetchedAt,
        rolledBack: initialProps.rolledBack,
        syncError: initialProps.syncError,
        mappingGaps: initialProps.mappingGaps,
    });
    const [refreshing, setRefreshing] = useState(false);
    const [nowMs, setNowMs] = useState<number | null>(null);
    const [theme, setTheme] = useState<ThemeMode>('light');
    const [mappingGapDismissed, setMappingGapDismissed] = useState(false);
    const [modelMapOpen, setModelMapOpen] = useState(false);
    const modelMapButtonRef = useRef<HTMLButtonElement>(null);
    const modelMapDialogRef = useRef<HTMLDivElement>(null);
    const [banner, setBanner] = useState<RefreshBanner | null>(() => {
        if (initialProps.syncError) {
            return {
                kind: 'warning',
                title: 'Sync notice',
                message: initialProps.syncError,
            };
        }
        return null;
    });

    useEffect(() => {
        setNowMs(Date.now());
        const interval = window.setInterval(() => setNowMs(Date.now()), 60_000);
        return () => window.clearInterval(interval);
    }, [syncState.fetchedAt]);

    useEffect(() => {
        if (!modelMapOpen) return;
        const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        const dialog = modelMapDialogRef.current;
        const focusables = () => {
            if (!dialog) return [] as HTMLElement[];
            return Array.from(
                dialog.querySelectorAll<HTMLElement>(
                    'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
                ),
            ).filter((element) => !element.hasAttribute('disabled'));
        };
        focusables()[0]?.focus();

        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.preventDefault();
                setModelMapOpen(false);
                return;
            }
            if (event.key !== 'Tab') return;
            const items = focusables();
            if (items.length === 0) {
                event.preventDefault();
                dialog?.focus();
                return;
            }
            const first = items[0]!;
            const last = items[items.length - 1]!;
            const active = document.activeElement;
            if (event.shiftKey) {
                if (active === first || !dialog?.contains(active)) {
                    event.preventDefault();
                    last.focus();
                }
            } else if (active === last || !dialog?.contains(active)) {
                event.preventDefault();
                first.focus();
            }
        };

        document.addEventListener('keydown', onKeyDown);
        return () => {
            document.removeEventListener('keydown', onKeyDown);
            if (previousFocus?.isConnected) previousFocus.focus();
            else modelMapButtonRef.current?.focus();
        };
    }, [modelMapOpen]);

    const mappingGapKey = `${syncState.fetchedAt}:${(syncState.mappingGaps ?? []).map((gap) => `${gap.provider}:${gap.rawId}`).join(',')}`;
    useEffect(() => {
        setMappingGapDismissed(false);
    }, [mappingGapKey]);

    useEffect(() => {
        const initial = resolveTheme(readStoredTheme(), detectSystemDark());
        setTheme(initial);
        applyThemeToDocument(initial);

        if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
        const mq = window.matchMedia('(prefers-color-scheme: dark)');
        const onChange = (event: MediaQueryListEvent) => {
            if (readStoredTheme() !== null) return;
            const next: ThemeMode = event.matches ? 'dark' : 'light';
            setTheme(next);
            applyThemeToDocument(next);
        };
        mq.addEventListener('change', onChange);
        return () => mq.removeEventListener('change', onChange);
    }, []);

    const handleToggleTheme = useCallback(() => {
        setTheme((prev) => {
            const next: ThemeMode = prev === 'dark' ? 'light' : 'dark';
            applyThemeToDocument(next);
            persistTheme(next);
            return next;
        });
    }, []);

    const [hideOldModels, setHideOldModels] = useState(DEFAULT_VIEW_DEFAULTS.filters.hideOldModels);
    const [oldBefore, setOldBefore] = useState(DEFAULT_VIEW_DEFAULTS.filters.oldBefore);
    const [hideLowIntel, setHideLowIntel] = useState(DEFAULT_VIEW_DEFAULTS.filters.hideLowIntel);
    const [intelThreshold, setIntelThreshold] = useState(DEFAULT_VIEW_DEFAULTS.filters.intelThreshold);
    const [sortOption, setSortOption] = useState<SortOptionId>(DEFAULT_VIEW_DEFAULTS.sortOption);
    const [chartMetric, setChartMetric] = useState<ChartMetric>(DEFAULT_VIEW_DEFAULTS.chartMetric);
    const [estimateProfile, setEstimateProfile] = useState<EstimateProfile>(DEFAULT_VIEW_DEFAULTS.estimateProfile);
    const [searchQuery, setSearchQuery] = useState('');
    const [planSelection, setPlanSelection] = useState<PlanSelection>(() =>
        defaultPlanSelection(initialProps.database.plans),
    );

    const storedFilters = useMemo(
        () => ({ hideOldModels, oldBefore, hideLowIntel, intelThreshold }),
        [hideOldModels, oldBefore, hideLowIntel, intelThreshold],
    );

    // Restore persisted controls once on mount. Runs in an effect so server-rendered
    // markup and the first client render match, avoiding a hydration mismatch.
    const hydrated = useRef(false);
    useEffect(() => {
        ensureZoomLock();
        const state = resolveViewState({
            stored: readStoredViewState(),
            plans: initialProps.database.plans,
            defaults: DEFAULT_VIEW_DEFAULTS,
        });
        setHideOldModels(state.filters.hideOldModels);
        setOldBefore(state.filters.oldBefore);
        setHideLowIntel(state.filters.hideLowIntel);
        setIntelThreshold(state.filters.intelThreshold);
        setSortOption(state.sortOption);
        setChartMetric(state.chartMetric);
        setEstimateProfile(state.estimateProfile);
        setPlanSelection(state.planSelection);
        hydrated.current = true;
    }, [initialProps.database.plans]);

    useEffect(() => {
        if (!hydrated.current) return;
        writeStoredViewState({ filters: storedFilters, sortOption, chartMetric, estimateProfile, planSelection });
    }, [storedFilters, sortOption, chartMetric, estimateProfile, planSelection]);

    const handleTogglePlan = useCallback((planId: string, selected: boolean) => {
        setPlanSelection((prev) => ({ ...prev, [planId]: selected }));
    }, []);

    const handleResetView = useCallback(() => {
        setSearchQuery('');
        setHideOldModels(DEFAULT_VIEW_DEFAULTS.filters.hideOldModels);
        setOldBefore(DEFAULT_VIEW_DEFAULTS.filters.oldBefore);
        setHideLowIntel(DEFAULT_VIEW_DEFAULTS.filters.hideLowIntel);
        setIntelThreshold(DEFAULT_VIEW_DEFAULTS.filters.intelThreshold);
        setSortOption(DEFAULT_VIEW_DEFAULTS.sortOption);
        setChartMetric(DEFAULT_VIEW_DEFAULTS.chartMetric);
        setEstimateProfile(DEFAULT_VIEW_DEFAULTS.estimateProfile);
        setPlanSelection(defaultPlanSelection(initialProps.database.plans));
    }, [initialProps.database.plans]);

    const handleRefresh = useCallback(async () => {
        setRefreshing(true);
        setBanner(null);
        try {
            const headers: Record<string, string> = {
                Accept: 'application/json',
            };
            const xsrfCookie = readXsrfCookie();
            if (initialProps.csrfToken) {
                headers['X-CSRF-TOKEN'] = initialProps.csrfToken;
            } else if (xsrfCookie) {
                headers['X-XSRF-TOKEN'] = xsrfCookie;
            }

            const response = await fetch(initialProps.refreshUrl, {
                method: 'POST',
                headers,
                credentials: 'same-origin',
            });

            let parsed: ParsedRefreshPayload | null = null;
            try {
                parsed = (await response.json()) as ParsedRefreshPayload;
            } catch {
                parsed = null;
            }

            const outcome = resolveRefreshOutcome(
                response.status,
                response.ok,
                response.headers.get('Retry-After'),
                parsed,
                syncState,
            );
            if (outcome.nextSyncState) {
                setSyncState(outcome.nextSyncState);
            }
            if (outcome.banner) {
                setBanner(outcome.banner);
            }
        } catch (err) {
            setBanner({
                kind: 'error',
                title: 'Failed to refresh comparison data',
                message: err instanceof Error ? err.message : 'Network request failed.',
            });
        } finally {
            setRefreshing(false);
        }
    }, [initialProps.csrfToken, initialProps.refreshUrl, syncState]);

    const normalized = useMemo(
        () =>
            normalizePlanComparisonDatabase(
                syncState.database,
                {
                    hideOldModels,
                    oldBefore,
                    hideLowIntel,
                    intelThreshold,
                    searchQuery,
                },
                planSelection,
                estimateProfile,
            ),
        [
            syncState.database,
            hideOldModels,
            oldBefore,
            hideLowIntel,
            intelThreshold,
            searchQuery,
            planSelection,
            estimateProfile,
        ],
    );

    const creditRows = useMemo(() => sortRows(normalized.creditRows, sortOption), [normalized.creditRows, sortOption]);

    const dotRows = useMemo(() => sortRows(normalized.dotRows, sortOption), [normalized.dotRows, sortOption]);

    const syncText = useMemo(() => {
        if (!syncState.fetchedAt) return 'No cached snapshot yet';
        const base = `Data from ${fetchedLabel(syncState.fetchedAt)}`;
        const when = nowMs == null ? base : `${base} (${ageText(syncState.fetchedAt, nowMs)})`;
        return syncState.rolledBack ? `${when} — restored from backup` : when;
    }, [syncState.fetchedAt, syncState.rolledBack, nowMs]);

    const isOldData = useMemo(() => {
        if (!syncState.fetchedAt || nowMs == null) return false;
        const ms = nowMs - Date.parse(syncState.fetchedAt);
        return !Number.isNaN(ms) && ms > STALE_AFTER_MS;
    }, [syncState.fetchedAt, nowMs]);

    return (
        <>
            <Head title="Plan comparison by model" />
            <div className="min-h-screen bg-slate-50 text-slate-900 dark:bg-zinc-950 dark:text-zinc-100">
                <div className="mx-auto max-w-7xl space-y-3 px-4 py-4 sm:space-y-4 sm:px-6 lg:px-8">
                    <header className="flex flex-wrap items-center justify-between gap-3">
                        <div className="space-y-0.5">
                            <h1 className="text-xl font-bold tracking-tight text-slate-900 sm:text-2xl dark:text-zinc-50">
                                Plan comparison by model
                            </h1>
                            <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-slate-500 dark:text-zinc-400">
                                <span>{syncText}</span>
                                {isOldData && (
                                    <span className="inline-flex items-center rounded-md bg-amber-100 px-1.5 py-0.5 text-[11px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-200">
                                        Stale
                                    </span>
                                )}
                                <span aria-hidden="true">·</span>
                                <span className="text-slate-600 dark:text-zinc-300">
                                    {creditRows.length} model{creditRows.length === 1 ? '' : 's'}
                                </span>
                            </div>
                        </div>
                        <div className="flex items-center gap-2">
                            <button
                                type="button"
                                ref={modelMapButtonRef}
                                onClick={() => setModelMapOpen(true)}
                                aria-haspopup="dialog"
                                aria-expanded={modelMapOpen}
                                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 shadow-xs transition hover:bg-slate-50 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                            >
                                Model map
                            </button>
                            <button
                                type="button"
                                onClick={handleRefresh}
                                disabled={refreshing}
                                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 shadow-xs transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                            >
                                {refreshing ? 'Refreshing...' : 'Refresh data'}
                            </button>
                            <button
                                type="button"
                                onClick={handleToggleTheme}
                                aria-pressed={theme === 'dark'}
                                aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 shadow-xs transition hover:bg-slate-50 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-200 dark:hover:bg-zinc-800"
                            >
                                <ThemeIcon theme={theme} />
                                <span>{theme === 'dark' ? 'Light' : 'Dark'}</span>
                            </button>
                        </div>
                    </header>

                    {mappingGapDismissed === false && (syncState.mappingGaps?.length ?? 0) > 0 && (
                        <div
                            role="alert"
                            className="flex items-start justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5 text-sm text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-200"
                        >
                            <div className="space-y-0.5">
                                <p className="font-semibold">Unmapped model IDs</p>
                                <p className="text-xs opacity-90">
                                    {(syncState.mappingGaps ?? [])
                                        .map((gap) => `${gap.provider}: ${gap.rawId}`)
                                        .join(', ')}
                                    . Update packages/plan-comparison/crawl/modelmap/modelmap.go manually, then re-sync.
                                </p>
                            </div>
                            <button
                                type="button"
                                onClick={() => setMappingGapDismissed(true)}
                                className="shrink-0 rounded px-2 py-0.5 text-xs font-medium opacity-75 hover:opacity-100"
                            >
                                Dismiss
                            </button>
                        </div>
                    )}

                    {banner && (
                        <div
                            role="alert"
                            className={
                                banner.kind === 'error'
                                    ? 'flex items-start justify-between gap-3 rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-sm text-red-900 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-200'
                                    : 'flex items-start justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5 text-sm text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-200'
                            }
                        >
                            <div className="space-y-0.5">
                                <p className="font-semibold">{banner.title}</p>
                                <p className="text-xs opacity-90">{banner.message}</p>
                            </div>
                            <button
                                type="button"
                                onClick={() => setBanner(null)}
                                className="shrink-0 rounded px-2 py-0.5 text-xs font-medium opacity-75 hover:opacity-100"
                            >
                                Dismiss
                            </button>
                        </div>
                    )}

                    {modelMapOpen && (
                        <div
                            ref={modelMapDialogRef}
                            role="dialog"
                            aria-modal="true"
                            aria-labelledby="model-map-title"
                            aria-describedby="model-map-description"
                            tabIndex={-1}
                            onMouseDown={(event) => {
                                if (event.target === event.currentTarget) setModelMapOpen(false);
                            }}
                            className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4"
                        >
                            <div className="flex max-h-[80vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xl dark:border-zinc-700 dark:bg-zinc-900">
                                <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3 dark:border-zinc-800">
                                    <div>
                                        <p
                                            id="model-map-title"
                                            className="text-sm font-semibold text-slate-900 dark:text-zinc-50"
                                        >
                                            Model map
                                        </p>
                                        <p
                                            id="model-map-description"
                                            className="text-xs text-slate-500 dark:text-zinc-400"
                                        >
                                            Canonical ID → provider raw IDs. Edit
                                            packages/plan-comparison/crawl/modelmap/modelmap.go, then re-sync.
                                        </p>
                                    </div>
                                    <button
                                        type="button"
                                        onClick={() => setModelMapOpen(false)}
                                        className="shrink-0 rounded px-2 py-1 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-zinc-300 dark:hover:bg-zinc-800"
                                    >
                                        Close
                                    </button>
                                </div>
                                <div className="overflow-auto px-4 py-3">
                                    <table className="w-full text-left text-xs">
                                        <thead className="text-slate-500 dark:text-zinc-400">
                                            <tr>
                                                <th className="py-1 pr-3 font-medium">Canonical ID</th>
                                                <th className="py-1 pr-3 font-medium">Provider</th>
                                                <th className="py-1 font-medium">Raw ID</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {modelMapRows(initialProps.modelMap ?? [], syncState.mappingGaps ?? []).map(
                                                (row) => (
                                                    <tr
                                                        key={`${row.canonicalId}:${row.provider}:${row.rawId}`}
                                                        className={
                                                            row.isGap
                                                                ? 'bg-amber-50 text-amber-900 dark:bg-amber-950/40 dark:text-amber-200'
                                                                : 'text-slate-700 dark:text-zinc-300'
                                                        }
                                                    >
                                                        <td className="py-1 pr-3 font-mono">{row.canonicalId}</td>
                                                        <td className="py-1 pr-3">{row.provider}</td>
                                                        <td className="py-1 font-mono">{row.rawId}</td>
                                                    </tr>
                                                ),
                                            )}
                                        </tbody>
                                    </table>
                                    {(syncState.mappingGaps?.length ?? 0) > 0 && (
                                        <div className="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-200">
                                            <p className="font-semibold">Current gaps</p>
                                            <p className="font-mono">
                                                {(syncState.mappingGaps ?? [])
                                                    .map((gap) => `${gap.provider}: ${gap.rawId}`)
                                                    .join(', ')}
                                            </p>
                                        </div>
                                    )}
                                </div>
                            </div>
                        </div>
                    )}

                    <PlanComparisonPlanCards
                        planCards={normalized.planCards}
                        selection={planSelection}
                        onToggle={handleTogglePlan}
                    />

                    <PlanComparisonFilterBar
                        sortOption={sortOption}
                        onSortOptionChange={setSortOption}
                        estimateProfile={estimateProfile}
                        onEstimateProfileChange={setEstimateProfile}
                        hideOldModels={hideOldModels}
                        onHideOldModelsChange={setHideOldModels}
                        oldBefore={oldBefore}
                        onOldBeforeChange={setOldBefore}
                        hideLowIntel={hideLowIntel}
                        onHideLowIntelChange={setHideLowIntel}
                        intelThreshold={intelThreshold}
                        onIntelThresholdChange={setIntelThreshold}
                        searchQuery={searchQuery}
                        onSearchQueryChange={setSearchQuery}
                        onReset={handleResetView}
                    />

                    {normalized.creditRows.length === 0 && searchQuery.trim() !== '' && (
                        <p className="rounded-lg bg-white px-4 py-2 text-sm text-slate-600 shadow-xs dark:bg-zinc-900 dark:text-zinc-300">
                            No models match &ldquo;{searchQuery.trim()}&rdquo;.
                        </p>
                    )}

                    <div className="grid gap-4 lg:grid-cols-2">
                        <PlanComparisonCreditBarChart
                            rows={creditRows}
                            skipped={normalized.skippedModelNames}
                            noRequest={normalized.noRequestModelNames}
                            plans={normalized.selectedPlans}
                            metric={chartMetric}
                            onMetricChange={setChartMetric}
                        />

                        <PlanComparisonRequestDotChart
                            rows={dotRows}
                            noRequest={normalized.noRequestModelNames}
                            plans={normalized.selectedPlans}
                        />
                    </div>
                </div>
            </div>
        </>
    );
}
