import { describe, expect, it } from 'vitest';
import { commandCodeOutputTokens, estimateRequests, openKodoCostMicros, weTruncate2Sig } from './estimate-profile';

describe('openkodo profile (PricingPage script)', () => {
    it('rounds cost micros half-up then floors then truncates (hy4-flash)', () => {
        // (10000*70000 + 90000*3000 + 500*281000)/1e6 = 1110.5 -> 1111
        expect(openKodoCostMicros({ input: 0.07, output: 0.281, cache_read: 0.003 })).toBe(1111);
        // floor(40_000_000 / 1111) = 36003 -> we -> 36000
        expect(
            estimateRequests('openkodo', 40, { input: 0.07, output: 0.281, cache_read: 0.003 }, null, 'hy4-flash'),
        ).toBe(36000);
    });
    it('matches published lite numbers for deepseek-v4.1-flash', () => {
        expect(
            estimateRequests(
                'openkodo',
                40,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                null,
                'deepseek-v4.1-flash',
            ),
        ).toBe(19000);
    });
    it('weTruncate2Sig mirrors the script helper', () => {
        expect(weTruncate2Sig(99)).toBe(99);
        expect(weTruncate2Sig(19323)).toBe(19000);
        expect(weTruncate2Sig(505)).toBe(500);
    });
});

describe('commandcode profile (script 8069 / Go buildCCEstimate)', () => {
    it('uses vendor output tokens by model id prefix', () => {
        expect(commandCodeOutputTokens('glm-5.3')).toBe(150);
        expect(commandCodeOutputTokens('gpt-6-luna')).toBe(160);
        expect(commandCodeOutputTokens('claude-haiku-5-5')).toBe(180);
        expect(commandCodeOutputTokens('minimax-m4')).toBe(125);
        expect(commandCodeOutputTokens('deepseek-v4.1-flash')).toBe(200);
    });
    it('recomputes with toPrecision(3) rounding', () => {
        // cost=(800*0.15 + 200*0.6 + 50000*0.003)/1e6=0.00039; 10/0.00039=25641... -> 25600
        expect(
            estimateRequests(
                'commandcode',
                10,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                null,
                'deepseek-v4.1-flash',
            ),
        ).toBe(25600);
    });
});

describe('estimateRequests fallbacks', () => {
    it('returns nativeEst for native profile, null pricing, and non-positive cost/budget', () => {
        const p = { input: 0.15, output: 0.6, cache_read: 0.003 };
        expect(estimateRequests('native', 40, p, 12345, 'x')).toBe(12345);
        expect(estimateRequests('openkodo', 40, null, 777, 'x')).toBe(777);
        expect(estimateRequests('openkodo', 40, { input: 0, output: 0, cache_read: 0 }, 777, 'x')).toBe(777);
        expect(estimateRequests('commandcode', 0, p, 777, 'x')).toBe(777);
        expect(estimateRequests('commandcode', 10, p, null, 'x')).not.toBeNull();
    });
});
