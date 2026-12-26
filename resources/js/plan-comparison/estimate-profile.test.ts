import { describe, expect, it } from 'vitest';
import {
    activeDealMultiple,
    commandCodeOutputTokens,
    estimateProfileValues,
    estimateRequests,
    openKodoCostMicros,
    weTruncate2Sig,
} from './estimate-profile';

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

describe('tokenharbor profile', () => {
    const NOW = new Date('2026-12-11T12:00:00Z');

    it('applies the GLM rate boost on the write-fallback cost', () => {
        // uncached priced at input (cache_write 0): (2000*.15 + 8000*.03 + 1000*.5)/1e6 = .00104
        // base = floor(10/.00104) = 9615, boosted = floor(9615/.5) = 19230
        expect(
            estimateRequests(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: 0 },
                null,
                'glm-5.3-flash',
                NOW,
                'tokenharbor',
            ),
        ).toBe(19230);
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: 0 },
                null,
                'glm-5.3-flash',
                NOW,
                'tokenharbor',
            ),
        ).toEqual({ request: 19230, baseRequest: 9615 });
    });

    it('prices uncached tokens at the input price even when cache_write differs (Haiku-like)', () => {
        // (2000*.1 + 8000*.01 + 1000*.5)/1e6 = .00078 -> 12820
        expect(
            estimateRequests(
                'tokenharbor',
                10,
                { input: 0.1, output: 0.5, cache_read: 0.01, cache_write: 0.125 },
                null,
                'gpt-6-luna',
                NOW,
            ),
        ).toBe(12820);
    });

    it('does not boost expired-window models', () => {
        // qwen3.8-flash input-priced cost .000898 -> 11135, window ended 2026-10-04
        expect(
            estimateRequests(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.47, cache_read: 0.016, cache_write: 0.2 },
                null,
                'qwen3.8-flash',
                NOW,
            ),
        ).toBe(11135);
        expect(activeDealMultiple('qwen3.8-flash', new Date('2026-09-25T00:00:00Z'))).toBe(2);
        expect(activeDealMultiple('qwen3.8-flash', NOW)).toBeNull();
        expect(activeDealMultiple('glm-5.3-flash', NOW)).toBe(2);
        expect(activeDealMultiple('deepseek-v4.1-flash-1017', NOW)).toBeNull();
    });

    it('effective-priced promo models (DS1214) compute directly from discounted unit prices with no boost split', () => {
        // stored prices are already discounted: (2000*.15 + 8000*.003 + 1000*.6)/1e6 = .000924 -> 10822
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.6, cache_read: 0.003, cache_write: null },
                null,
                'deepseek-v4.1-flash-1214',
                NOW,
                'tokenharbor',
            ),
        ).toEqual({ request: 10822, baseRequest: 10822 });
    });

    it('anchors Token Harbor own promo plans on stored total/base', () => {
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.6, cache_read: 0.003, cache_write: null },
                10822,
                'deepseek-v4.1-flash-1214',
                NOW,
                'tokenharbor',
                5411,
            ),
        ).toEqual({ request: 10822, baseRequest: 5411 });
    });

    it('does not apply the boost without a Token Harbor provider (e.g. Command Code pricing)', () => {
        const glmPricing = { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: 0 };
        expect(
            estimateProfileValues('tokenharbor', 10, glmPricing, null, 'glm-5.3-flash', NOW, 'command-code'),
        ).toEqual({ request: 9615, baseRequest: 9615 });
        expect(estimateRequests('tokenharbor', 10, glmPricing, null, 'glm-5.3-flash', NOW)).toBe(9615);
    });

    it('falls back to native est when pricing is all zero (Muse)', () => {
        expect(
            estimateRequests(
                'tokenharbor',
                10,
                { input: 0, output: 0, cache_read: 0, cache_write: null },
                13661,
                'muse-ember-1.1',
                NOW,
            ),
        ).toBe(13661);
    });

    it('anchors Token Harbor own plans on the backend native estimate (server costs)', () => {
        // deepseek-v4.1-flash: catalog-derived cost (2000*.3+8000*.0015+1000*1.2)/1e6=.001812
        // would give 5518, but the script's server cost is .001856 -> 5387, which is
        // what the backend stored. The TH profile must not recompute it from prices.
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.3, output: 1.2, cache_read: 0.0015, cache_write: null },
                5387,
                'deepseek-v4.1-flash',
                NOW,
                'tokenharbor',
            ),
        ).toEqual({ request: 5387, baseRequest: 5387 });
        // GLM: stored backend base splits the boosted native total even when
        // stored pricing is unusable.
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0, output: 0, cache_read: 0, cache_write: null },
                19230,
                'glm-5.3-flash',
                NOW,
                'tokenharbor',
                9615,
            ),
        ).toEqual({ request: 19230, baseRequest: 9615 });
    });

    it('recomputes a Vercel plan under the Token Harbor profile without Token Harbor boosts', () => {
        expect(
            estimateProfileValues(
                'tokenharbor',
                25,
                { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: null },
                null,
                'glm-5.3-flash',
                NOW,
                'vercel',
                null,
            ),
        ).toEqual({ request: 24038, baseRequest: 24038 });
    });

    it('recomputes an OpenDesign plan under the Token Harbor profile without Token Harbor boosts', () => {
        expect(
            estimateProfileValues(
                'tokenharbor',
                60,
                { input: 0.075, output: 0.25, cache_read: 0.015, cache_write: null },
                null,
                'glm-5.3-flash',
                NOW,
                'opendesign',
                null,
            ),
        ).toEqual({ request: 115384, baseRequest: 115384 });
    });

    it('recomputes an OpenKodo Go plan without Token Harbor boosts', () => {
        const glmPricing = { input: 1.4, output: 4.4, cache_read: 0.26, cache_write: null };
        expect(estimateProfileValues('openkodo', 75, glmPricing, null, 'glm-5.3', NOW, 'openkodo')).toEqual({
            request: 1800,
            baseRequest: 1800,
        });
        expect(estimateProfileValues('tokenharbor', 75, glmPricing, null, 'glm-5.3', NOW, 'openkodo')).toEqual({
            request: 8081,
            baseRequest: 8081,
        });
    });

    it('evaluates windowed deals at the script instants [from, until)', () => {
        expect(activeDealMultiple('qwen3.8-flash', new Date('2026-09-20T12:59:59Z'))).toBeNull();
        expect(activeDealMultiple('qwen3.8-flash', new Date('2026-09-20T13:00:00Z'))).toBe(2);
        expect(activeDealMultiple('qwen3.8-flash', new Date('2026-10-04T13:00:00Z'))).toBeNull();
        expect(activeDealMultiple('deepseek-v4.1-flash', new Date('2026-09-23T23:59:59Z'))).toBe(2);
        expect(activeDealMultiple('deepseek-v4.1-flash', new Date('2026-09-24T00:00:00Z'))).toBeNull();
        expect(activeDealMultiple('claude-haiku-5.5', new Date('2026-10-15T13:00:00Z'))).toBeNull();
    });
});

describe('opencode profile (Console script shapes)', () => {
    it('recomputes cross-provider plans with the default shape', () => {
        // cost = (800*1 + 65000*0.2 + 250*3.2)/1e6 = 0.0146; 60/0.0146 = 4109.58... -> 4110
        expect(
            estimateRequests(
                'opencode',
                60,
                { input: 1, output: 3.2, cache_read: 0.2 },
                null,
                'glm-5',
                undefined,
                'commandcode',
            ),
        ).toBe(4110);
    });

    it('resolves override shapes through DB-id aliases', () => {
        // deepseek-v4.1-flash-1214 -> deepseek-v4.1-flash shape (410/71300/310):
        // cost = 0.0004614; 100/0.0004614 = 216716.9... -> 217000 (default shape would give 215000)
        expect(
            estimateRequests(
                'opencode',
                100,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                null,
                'deepseek-v4.1-flash-1214',
                undefined,
                'commandcode',
            ),
        ).toBe(217000);
        // muse-spark-1.3 -> muse-spark-1.3-contributor shape (620/71400/300):
        // cost = 0.0002648; 60/0.0002648 = 226586.09... -> 227000
        expect(
            estimateRequests(
                'opencode',
                60,
                { input: 0.1, output: 0.2, cache_read: 0.002 },
                null,
                'muse-spark-1.3',
                undefined,
                'commandcode',
            ),
        ).toBe(227000);
    });

    it('resolves hy4.1-flash through the hy4-flash OpenCode shape alias', () => {
        // hy4.1-flash -> hy4-flash shape (410/71300/310):
        // hy4-flash shape cost = 0.00032971 -> roundSig(0.2*60/cost) = 36400 * 5 = 182000 (default shape gives 187000)
        expect(
            estimateRequests(
                'opencode',
                60,
                { input: 0.07, output: 0.281, cache_read: 0.003 },
                null,
                'hy4.1-flash',
                undefined,
                'commandcode',
            ),
        ).toBe(182000);
    });

    it('anchors OpenCode own plans on the backend native estimate', () => {
        expect(
            estimateProfileValues(
                'opencode',
                100,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                216000,
                'deepseek-v4.1-flash-1214',
                undefined,
                'opencode',
            ),
        ).toEqual({ request: 216000, baseRequest: 216000 });
    });

    it('falls back to native for missing pricing, zero cost, and non-positive budget', () => {
        const p = { input: 0.15, output: 0.6, cache_read: 0.003 };
        expect(estimateRequests('opencode', 60, null, 777, 'glm-5', undefined, 'commandcode')).toBe(777);
        expect(
            estimateRequests(
                'opencode',
                60,
                { input: 0, output: 0, cache_read: 0 },
                777,
                'glm-5',
                undefined,
                'commandcode',
            ),
        ).toBe(777);
        expect(estimateRequests('opencode', 0, p, 777, 'glm-5', undefined, 'commandcode')).toBe(777);
    });
});
