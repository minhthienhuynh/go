import type { DatabasePayload, SyncResult } from './types';

export interface RefreshBanner {
    kind: 'error' | 'warning';
    title: string;
    message: string;
}

export interface ParsedRefreshPayload extends Partial<SyncResult> {
    message?: string;
    error?: string;
}

interface RefreshOutcome {
    nextSyncState?: SyncResult;
    banner: RefreshBanner | null;
}

export function fetchedLabel(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return iso;
    const formatted = date.toLocaleString('en-US', {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
        timeZone: 'UTC',
    });
    return `${formatted} UTC`;
}

export function ageText(fromIso: string, now: number): string {
    const ms = now - Date.parse(fromIso);
    if (Number.isNaN(ms) || ms < 0) return 'just now';
    const minutes = Math.floor(ms / 60000);
    if (minutes < 1) return 'just now';
    if (minutes < 60) return `${minutes} minute${minutes === 1 ? '' : 's'} ago`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours} hour${hours === 1 ? '' : 's'} ago`;
    const days = Math.floor(hours / 24);
    return `${days} day${days === 1 ? '' : 's'} ago`;
}

function hasUsableDatabase(db: DatabasePayload | undefined | null): boolean {
    if (!db) return false;
    return db.models.length > 0 || db.plan_models.length > 0 || db.plans.length > 0;
}

export function resolveRefreshOutcome(
    status: number,
    ok: boolean,
    retryAfter: string | null,
    parsed: ParsedRefreshPayload | null,
    current: SyncResult,
): RefreshOutcome {
    if (status === 429) {
        const hint = retryAfter
            ? ` Please wait ${retryAfter}s before trying again.`
            : ' Please wait a moment before trying again.';
        return {
            banner: {
                kind: 'warning',
                title: 'Too many refresh requests',
                message: parsed?.message || `Refresh is rate-limited.${hint}`,
            },
        };
    }

    if (!ok) {
        const nextSyncState =
            parsed?.database && hasUsableDatabase(parsed.database) && !hasUsableDatabase(current.database)
                ? {
                      database: parsed.database,
                      fetchedAt: parsed.fetchedAt ?? current.fetchedAt,
                      rolledBack: Boolean(parsed.rolledBack),
                      syncError: parsed.syncError ?? null,
                      mappingGaps: parsed.mappingGaps ?? current.mappingGaps,
                  }
                : undefined;
        return {
            nextSyncState,
            banner: {
                kind: 'error',
                title: 'Refresh failed',
                message:
                    parsed?.syncError || parsed?.message || parsed?.error || `Request failed with status ${status}.`,
            },
        };
    }

    if (!parsed || !parsed.database) {
        return {
            banner: {
                kind: 'error',
                title: 'Refresh failed',
                message: 'Unexpected response while refreshing data.',
            },
        };
    }

    const nextSyncState: SyncResult = {
        database:
            hasUsableDatabase(parsed.database) || !hasUsableDatabase(current.database)
                ? parsed.database
                : current.database,
        fetchedAt: parsed.fetchedAt ?? current.fetchedAt,
        rolledBack: Boolean(parsed.rolledBack),
        syncError: parsed.syncError ?? null,
        mappingGaps: parsed.mappingGaps ?? current.mappingGaps,
    };

    return {
        nextSyncState,
        banner: parsed.syncError
            ? {
                  kind: 'warning',
                  title: 'Sync fell back to cached data',
                  message: parsed.syncError,
              }
            : null,
    };
}
