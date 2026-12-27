export type SortKey = 'release' | 'name' | 'context' | 'intelligence' | 'inputPrice';

export type SortOptionId =
    | 'newest'
    | 'oldest'
    | 'name-asc'
    | 'name-desc'
    | 'context-desc'
    | 'intelligence-desc'
    | 'cheapest'
    | 'priciest';

export interface SortOption {
    key: SortKey;
    dir: 'asc' | 'desc';
}

export const SORT_OPTIONS: Record<SortOptionId, SortOption> = {
    newest: { key: 'release', dir: 'desc' },
    oldest: { key: 'release', dir: 'asc' },
    'name-asc': { key: 'name', dir: 'asc' },
    'name-desc': { key: 'name', dir: 'desc' },
    'context-desc': { key: 'context', dir: 'desc' },
    'intelligence-desc': { key: 'intelligence', dir: 'desc' },
    cheapest: { key: 'inputPrice', dir: 'asc' },
    priciest: { key: 'inputPrice', dir: 'desc' },
};

const collator = new Intl.Collator('en', { numeric: true, sensitivity: 'base' });

export interface SortableModelRow {
    release: number | null;
    name: string;
    context: number | null;
    intelligence: number | null;
    inputPrice: number | null;
}

/**
 * Sorts rows by the selected option, always placing null/undefined keys last
 * and breaking ties by model name.
 */
export function sortRows<T extends SortableModelRow>(rows: T[], optionId: SortOptionId): T[] {
    const { key, dir } = SORT_OPTIONS[optionId];
    return [...rows].sort((a, b) => {
        const ka = a[key];
        const kb = b[key];
        if (ka == null && kb == null) return 0;
        if (ka == null) return 1;
        if (kb == null) return -1;

        const d = typeof ka === 'string' ? collator.compare(ka, kb as string) : ka - (kb as number);
        if (d !== 0) return dir === 'asc' ? d : -d;

        return key === 'name' ? 0 : collator.compare(a.name, b.name);
    });
}
