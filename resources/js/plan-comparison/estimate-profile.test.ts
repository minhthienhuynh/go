import { describe, expect, it } from 'vitest';
import { commandCodeOutputTokens, estimateProfileValues, openKodoCostMicros, weTruncate2Sig } from './estimate-profile';

describe('openkodo profile (PricingPage script)', () => {
    it('rounds cost micros half-up then floors then truncates (hy4-flash)', () => {
        // (10000*70000 + 90000*3000 + 500*281000)/1e6 = 1110.5 -> 1111
        expect(openKodoCostMicros({ input: 0.07, output: 0.281, cache_read: 0.003 })).toBe(1111);
        // floor(40_000_000 / 1111) = 36003 -> truncate 2 sig = 36000
        expect(
            estimateProfileValues('openkodo', 40, { input: 0.07, output: 0.281, cache_read: 0.003 }, null, 'hy4-flash'),
        ).toBe(36000);
    });

    it('matches published lite numbers for deepseek-v4.1-flash', () => {
        expect(
            estimateProfileValues(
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

    it('recomputes OpenKodo formula on OpenKodo-priced GLM', () => {
        const glmPricing = { input: 1.4, output: 4.4, cache_read: 0.26 };
        expect(estimateProfileValues('openkodo', 75, glmPricing, null, 'glm-5.3')).toBe(1800);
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
            estimateProfileValues(
                'commandcode',
                10,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                null,
                'deepseek-v4.1-flash',
            ),
        ).toBe(25600);
    });

    it('recomputes CC formula rather than stored native est', () => {
        expect(
            estimateProfileValues(
                'commandcode',
                10,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                23800,
                'deepseek-v4.1-flash-1214',
            ),
        ).toBe(25600);
    });
});

describe('estimateProfileValues fallbacks', () => {
    it('returns nativeEst for native profile, null pricing, and non-positive cost/budget', () => {
        const p = { input: 0.15, output: 0.6, cache_read: 0.003 };
        expect(estimateProfileValues('native', 40, p, 12345, 'x')).toBe(12345);
        expect(estimateProfileValues('openkodo', 40, null, 777, 'x')).toBe(777);
        expect(estimateProfileValues('openkodo', 40, { input: 0, output: 0, cache_read: 0 }, 777, 'x')).toBe(777);
        expect(estimateProfileValues('commandcode', 0, p, 777, 'x')).toBe(777);
        expect(estimateProfileValues('commandcode', 10, p, null, 'x')).not.toBeNull();
    });
});

describe('tokenharbor profile', () => {
    it('computes TH shape from input price even when cache_write differs, without internal deal boost', () => {
        // (2000*.15 + 8000*.03 + 1000*.5)/1e6 = .00104 -> floor(10/.00104) = 9615
        const glmPricing = { input: 0.15, output: 0.5, cache_read: 0.03, cache_write: 0 };
        expect(estimateProfileValues('tokenharbor', 10, glmPricing, null, 'glm-5.3-flash')).toBe(9615);
        // uncached uses input (not cache_write .2): (2000*.15 + 8000*.016 + 1000*.47)/1e6 = .000898 -> 11135
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.15, output: 0.47, cache_read: 0.016, cache_write: 0.2 },
                null,
                'qwen3.8-flash',
            ),
        ).toBe(11135);
    });

    it('prices Haiku-like GLM tokens at input price (cache_write .125)', () => {
        // (2000*.1 + 8000*.01 + 1000*.5)/1e6 = .00078 -> 12820
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.1, output: 0.5, cache_read: 0.01, cache_write: 0.125 },
                null,
                'gpt-6-luna',
            ),
        ).toBe(12820);
    });

    it('recomputes TH formula from budget and price rather than stored native est/base', () => {
        // cost (2000*.3+8000*.0015+1000*1.2)/1e6 = .001812 -> floor(10/.001812) = 5518, not native 5387
        expect(
            estimateProfileValues(
                'tokenharbor',
                10,
                { input: 0.3, output: 1.2, cache_read: 0.0015 },
                5387,
                'deepseek-v4.1-flash',
            ),
        ).toBe(5518);
        // Non-positive cost still falls back to native estimate.
        expect(
            estimateProfileValues('tokenharbor', 10, { input: 0, output: 0, cache_read: 0 }, 19230, 'glm-5.3-flash'),
        ).toBe(19230);
    });

    it('effective-priced promo models (DS1214) compute from discounted unit prices ignoring native/base', () => {
        // stored prices are already discounted: (2000*.15 + 8000*.003 + 1000*.6)/1e6 = .000924 -> 10822
        const p = { input: 0.15, output: 0.6, cache_read: 0.003 };
        expect(estimateProfileValues('tokenharbor', 10, p, null, 'deepseek-v4.1-flash-1214')).toBe(10822);
        expect(estimateProfileValues('tokenharbor', 10, p, 10822, 'deepseek-v4.1-flash-1214')).toBe(10822);
    });

    it('recomputes cross-provider plans with TH shape on OpenKodo-priced GLM', () => {
        expect(
            estimateProfileValues('tokenharbor', 75, { input: 1.4, output: 4.4, cache_read: 0.26 }, null, 'glm-5.3'),
        ).toBe(8081);
    });
});

describe('opencode profile (Console script shapes)', () => {
    it('recomputes cross-provider plans with the default shape', () => {
        // cost = (800*1 + 65000*0.2 + 250*3.2)/1e6 = 0.0146; 60/0.0146 = 4109.58... -> 4110
        expect(estimateProfileValues('opencode', 60, { input: 1, output: 3.2, cache_read: 0.2 }, null, 'glm-5')).toBe(
            4110,
        );
    });

    it('mirrors backend roundSig(5h) then x5 rounding', () => {
        // cost .06605 (default shape) -> ratio 98765; roundSig(.2*98765)=19800 -> x5 -> 99000 (direct round3 would be 98800)
        expect(
            estimateProfileValues('opencode', 6523.97, { input: 1, output: 1, cache_read: 1 }, null, 'unknown-model'),
        ).toBe(99000);
    });

    it('resolves override shapes through DB-id aliases', () => {
        // deepseek-v4.1-flash-1214 -> deepseek-v4.1-flash shape (410/71300/310):
        // cost = 0.0004614; roundSig(0.2*100/0.0004614) = 43300; 43300*5 = 216500 -> toPrecision(3) = 217000
        expect(
            estimateProfileValues(
                'opencode',
                100,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                null,
                'deepseek-v4.1-flash-1214',
            ),
        ).toBe(217000);
    });

    it('uses the latest Console override shapes for kimi-k3.2-flash and muse-ember-1.1', () => {
        expect(
            estimateProfileValues(
                'opencode',
                15,
                { input: 0.3, output: 1.2, cache_read: 0.006 },
                null,
                'kimi-k3.2-flash',
            ),
        ).toBe(13300);
        expect(
            estimateProfileValues(
                'opencode',
                60,
                { input: 0.07, output: 0.35, cache_read: 0.002 },
                null,
                'muse-ember-1.1',
            ),
        ).toBe(206000);
    });

    it('resolves hy4.1-flash through the hy4-flash OpenCode shape alias', () => {
        // hy4.1-flash -> hy4-flash shape (410/71300/310): cost = 0.00032971 -> roundSig(0.2*60/cost) = 36400 * 5 = 182000
        expect(
            estimateProfileValues(
                'opencode',
                60,
                { input: 0.07, output: 0.281, cache_read: 0.003 },
                null,
                'hy4.1-flash',
            ),
        ).toBe(182000);
    });

    it('recomputes OpenCode formula rather than stored native est', () => {
        expect(
            estimateProfileValues(
                'opencode',
                100,
                { input: 0.15, output: 0.6, cache_read: 0.003 },
                216000,
                'deepseek-v4.1-flash-1214',
            ),
        ).toBe(217000);
    });

    it('falls back to native for missing pricing, zero cost, and non-positive budget', () => {
        const p = { input: 0.15, output: 0.6, cache_read: 0.003 };
        expect(estimateProfileValues('opencode', 60, null, 777, 'glm-5')).toBe(777);
        expect(estimateProfileValues('opencode', 60, { input: 0, output: 0, cache_read: 0 }, 777, 'glm-5')).toBe(777);
        expect(estimateProfileValues('opencode', 0, p, 777, 'glm-5')).toBe(777);
    });
});
