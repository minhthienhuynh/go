import type { PricingWindow } from './types';

const DAY_LABELS = ['', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as const;
const WEEKDAY_TO_ISO: Record<string, number> = { Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6, Sun: 7 };

function isoWeekdayFromUtcDay(utcDay: number): number {
    return utcDay === 0 ? 7 : utcDay;
}

export function isPeakAt(windows: PricingWindow[], now: Date = new Date()): boolean {
    const isoDay = isoWeekdayFromUtcDay(now.getUTCDay());
    const minute = now.getUTCHours() * 60 + now.getUTCMinutes();
    return windows.some(
        (w) => w.days.includes(isoDay) && minute >= w.start_minute_utc && minute < w.end_minute_utc,
    );
}

export function nextTransition(windows: PricingWindow[], now: Date = new Date()): Date | null {
    if (windows.length === 0) return null;
    const dayStart = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
    let best: number | null = null;
    for (let offset = 0; offset <= 7; offset++) {
        const dateMs = dayStart + offset * 86_400_000;
        const isoDay = isoWeekdayFromUtcDay(new Date(dateMs).getUTCDay());
        for (const w of windows) {
            if (!w.days.includes(isoDay)) continue;
            for (const minute of [w.start_minute_utc, w.end_minute_utc]) {
                const candidate = dateMs + minute * 60_000;
                if (candidate > now.getTime() && (best == null || candidate < best)) {
                    best = candidate;
                }
            }
        }
    }
    return best == null ? null : new Date(best);
}

export function formatRemaining(ms: number): string {
    const totalMinutes = Math.max(1, Math.ceil(ms / 60_000));
    if (totalMinutes < 60) return `${totalMinutes}m`;
    if (totalMinutes < 1440) {
        const hours = Math.floor(totalMinutes / 60);
        const minutes = totalMinutes % 60;
        return minutes === 0 ? `${hours}h` : `${hours}h ${minutes}m`;
    }
    const days = Math.floor(totalMinutes / 1440);
    const hours = Math.floor((totalMinutes % 1440) / 60);
    return hours === 0 ? `${days}d` : `${days}d ${hours}h`;
}

export function deviceTimeZone(): string {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}

function normalizeGmtOffset(offset: string): string {
    const match = /^GMT([+-])(\d{1,2})(?::(\d{2}))?(?::(\d{2}))?$/.exec(offset.trim());
    if (!match) return offset;
    const [, sign, hours, minutes] = match;
    if (minutes && minutes !== '00') return `GMT${sign}${Number(hours)}:${minutes}`;
    return `GMT${sign}${Number(hours)}`;
}

export function deviceTimeZoneLabel(timeZone: string, now: Date = new Date()): string {
    if (timeZone === 'UTC') return 'UTC';
    let offset: string | undefined;
    try {
        const parts = new Intl.DateTimeFormat('en-US', {
            timeZone,
            timeZoneName: 'shortOffset',
        }).formatToParts(now);
        offset = parts.find((p) => p.type === 'timeZoneName')?.value;
    } catch {
        offset = undefined;
    }
    if (!offset) return timeZone;
    const normalized = offset === 'GMT' ? 'GMT' : normalizeGmtOffset(offset);
    return `${normalized} · ${timeZone}`;
}

function sortedUniqueDays(days: readonly number[]): number[] {
    return [...new Set(days.filter((d) => d >= 1 && d <= 7))].sort((a, b) => a - b);
}

function isCircularRun(sorted: number[]): { start: number; end: number } | null {
    const n = sorted.length;
    if (n === 0) return null;
    if (n === 1) return { start: sorted[0]!, end: sorted[0]! };
    // Find start = element after the largest gap (wrapping around the week).
    let bestGap = -1;
    let startIndex = 0;
    for (let i = 0; i < n; i++) {
        const current = sorted[i]!;
        const next = sorted[(i + 1) % n]!;
        const gap = ((next - current - 1 + 7) % 7) + 1; // steps to next, 1..7
        if (gap > bestGap) {
            bestGap = gap;
            startIndex = (i + 1) % n;
        }
    }
    const rotated = [...sorted.slice(startIndex), ...sorted.slice(0, startIndex)];
    for (let i = 1; i < n; i++) {
        const expected = ((rotated[0]! + i - 1) % 7) + 1;
        if (rotated[i] !== expected) return null;
    }
    return { start: rotated[0]!, end: rotated[n - 1]! };
}

function formatDaySet(days: readonly number[]): string {
    const sorted = sortedUniqueDays(days);
    if (sorted.length === 0 || sorted.length === 7) return 'Daily';
    const run = isCircularRun(sorted);
    if (run) {
        if (run.start === run.end) return DAY_LABELS[run.start]!;
        return `${DAY_LABELS[run.start]}–${DAY_LABELS[run.end]}`;
    }
    return sorted.map((d) => DAY_LABELS[d]).join(', ');
}

function formatMinuteOfDay(minute: number): string {
    const hours = Math.floor(minute / 60);
    const minutes = minute % 60;
    return `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}`;
}

export function formatPeakHoursUTC(windows: PricingWindow[]): string {
    if (windows.length === 0) return '';
    const groups = new Map<string, { days: number[]; ranges: string[] }>();
    for (const w of windows) {
        const days = sortedUniqueDays(w.days);
        const key = days.join(',');
        let group = groups.get(key);
        if (!group) {
            group = { days, ranges: [] };
            groups.set(key, group);
        }
        group.ranges.push(`${formatMinuteOfDay(w.start_minute_utc)}–${formatMinuteOfDay(w.end_minute_utc)}`);
    }
    const parts = [...groups.values()].map((g) => `${formatDaySet(g.days)} ${g.ranges.join(' & ')}`);
    return `${parts.join(' & ')} UTC`;
}

interface LocalGroup {
    range: string;
    days: Set<number>;
}

export function formatPeakHoursLocal(windows: PricingWindow[], timeZone: string, now: Date = new Date()): string {
    if (windows.length === 0) return '';
    const formatter = new Intl.DateTimeFormat('en-US', {
        timeZone,
        weekday: 'short',
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
    });
    const groups = new Map<string, LocalGroup>();
    const dayStart = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());

    const describe = (instant: Date): { isoDay: number; time: string } => {
        const parts = formatter.formatToParts(instant);
        const weekday = parts.find((p) => p.type === 'weekday')?.value ?? '';
        const hour = parts.find((p) => p.type === 'hour')?.value ?? '00';
        const minute = parts.find((p) => p.type === 'minute')?.value ?? '00';
        return { isoDay: WEEKDAY_TO_ISO[weekday] ?? 1, time: `${hour}:${minute}` };
    };

    for (let offset = 0; offset < 7; offset++) {
        const dateMs = dayStart + offset * 86_400_000;
        const isoDay = isoWeekdayFromUtcDay(new Date(dateMs).getUTCDay());
        for (const w of windows) {
            if (!w.days.includes(isoDay)) continue;
            const start = describe(new Date(dateMs + w.start_minute_utc * 60_000));
            const end = describe(new Date(dateMs + w.end_minute_utc * 60_000));
            const range = `${start.time}–${end.time}`;
            let group = groups.get(range);
            if (!group) {
                group = { range, days: new Set<number>() };
                groups.set(range, group);
            }
            group.days.add(start.isoDay);
        }
    }

    const parts: string[] = [];
    let previousDayLabel: string | null = null;
    for (const g of groups.values()) {
        const dayLabel = formatDaySet([...g.days]);
        parts.push(dayLabel === previousDayLabel ? g.range : `${dayLabel} ${g.range}`);
        previousDayLabel = dayLabel;
    }
    return parts.join(' & ');
}
