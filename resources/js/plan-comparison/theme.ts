export type ThemeMode = 'light' | 'dark';

export const THEME_STORAGE_KEY = 'pc-theme';

export function readStoredTheme(storage?: Pick<Storage, 'getItem'> | null): ThemeMode | null {
    try {
        const target = storage ?? (typeof localStorage !== 'undefined' ? localStorage : null);
        const value = target?.getItem(THEME_STORAGE_KEY);
        return value === 'light' || value === 'dark' ? value : null;
    } catch {
        return null;
    }
}

export function resolveTheme(stored: ThemeMode | null, prefersDark: boolean): ThemeMode {
    if (stored === 'light' || stored === 'dark') return stored;
    return prefersDark ? 'dark' : 'light';
}

export function detectSystemDark(): boolean {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

export function applyThemeToDocument(theme: ThemeMode, root?: HTMLElement | null): void {
    const el = root ?? (typeof document !== 'undefined' ? document.documentElement : null);
    if (!el) return;
    el.classList.toggle('dark', theme === 'dark');
    el.classList.toggle('light', theme === 'light');
    el.style.colorScheme = theme;
}

export function persistTheme(theme: ThemeMode, storage?: Pick<Storage, 'setItem'> | null): void {
    try {
        const target = storage ?? (typeof localStorage !== 'undefined' ? localStorage : null);
        target?.setItem(THEME_STORAGE_KEY, theme);
    } catch {
        // Ignore storage write errors in restricted browser contexts.
    }
}
