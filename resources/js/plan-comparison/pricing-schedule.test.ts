import { describe, expect, it } from 'vitest';
import {
    deviceTimeZoneLabel,
    formatPeakHoursLocal,
    formatPeakHoursUTC,
    formatRemaining,
    isPeakAt,
    nextTransition,
} from './pricing-schedule';

const monFri = [
    { days: [1, 2, 3, 4, 5], start_minute_utc: 60, end_minute_utc: 240 },
    { days: [1, 2, 3, 4, 5], start_minute_utc: 360, end_minute_utc: 600 },
];

describe('pricing schedule', () => {
    it('evaluates UTC window boundaries and weekends', () => {
        expect(isPeakAt(monFri, new Date('2026-12-15T01:00:00Z'))).toBe(true);
        expect(isPeakAt(monFri, new Date('2026-12-15T03:59:59Z'))).toBe(true);
        expect(isPeakAt(monFri, new Date('2026-12-15T04:00:00Z'))).toBe(false);
        expect(isPeakAt(monFri, new Date('2026-12-19T02:00:00Z'))).toBe(false);
    });

    it('finds the next transition', () => {
        expect(nextTransition(monFri, new Date('2026-12-15T02:00:00Z'))?.toISOString()).toBe(
            '2026-12-15T04:00:00.000Z',
        );
        expect(nextTransition(monFri, new Date('2026-12-15T04:30:00Z'))?.toISOString()).toBe(
            '2026-12-15T06:00:00.000Z',
        );
    });

    it('formats remaining time', () => {
        expect(formatRemaining(102 * 60_000)).toBe('1h 42m');
        expect(formatRemaining(3 * 86_400_000)).toBe('3d');
        expect(formatRemaining(30_000)).toBe('1m');
    });

    it('formats local windows with the device zone label', () => {
        const now = new Date('2026-12-15T00:00:00Z');
        expect(formatPeakHoursLocal(monFri, 'Asia/Ho_Chi_Minh', now)).toBe('Mon–Fri 08:00–11:00 & 13:00–17:00');
        expect(formatPeakHoursLocal(monFri, 'America/New_York', now)).toBe(
            'Sun–Thu 20:00–23:00 & Mon–Fri 01:00–05:00',
        );
        expect(deviceTimeZoneLabel('Asia/Ho_Chi_Minh', now)).toBe('GMT+7 · Asia/Ho_Chi_Minh');
        expect(deviceTimeZoneLabel('UTC', now)).toBe('UTC');
    });

    it('formats UTC windows', () => {
        expect(formatPeakHoursUTC(monFri)).toBe('Mon–Fri 01:00–04:00 & 06:00–10:00 UTC');
        expect(
            formatPeakHoursUTC([{ days: [1, 2, 3, 4, 5, 6, 7], start_minute_utc: 0, end_minute_utc: 840 }]),
        ).toBe('Daily 00:00–14:00 UTC');
    });

    it('formats a daily window in a positive-offset zone', () => {
        const daily = [{ days: [1, 2, 3, 4, 5, 6, 7], start_minute_utc: 0, end_minute_utc: 840 }];
        expect(formatPeakHoursLocal(daily, 'Asia/Ho_Chi_Minh', new Date('2026-12-15T00:00:00Z'))).toBe(
            'Daily 07:00–21:00',
        );
    });
});
