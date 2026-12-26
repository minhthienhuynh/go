import { describe, expect, it } from 'vitest';
import { rankModels, scoreModelName } from './search';

const MODELS = [
    { id: 'deepseek-v4-flash', name: 'DeepSeek V4 Flash' },
    { id: 'deepseek-v4-pro', name: 'DeepSeek V4 Pro' },
    { id: 'deepseek-v4.1-flash', name: 'DeepSeek V4.1 Flash 1017' },
    { id: 'deepseek-v4.1-flash-fast', name: 'DeepSeek V4.1 Flash Fast (latest)' },
    { id: 'glm-5.3-flash', name: 'GLM-5.3-Flash' },
    { id: 'glm-5.3-flashx', name: 'GLM-5.3 FlashX' },
    { id: 'glm-5.4', name: 'GLM-5.4' },
    { id: 'gpt-5.6-luna', name: 'GPT-5.6 Luna' },
    { id: 'gpt-6-luna', name: 'GPT-6 Luna' },
    { id: 'kimi-k2.5', name: 'Kimi K2.5' },
    { id: 'kimi-k2.7-code', name: 'Kimi K2.7 Code' },
    { id: 'kimi-k3', name: 'Kimi K3' },
    { id: 'longcat-2.0', name: 'LongCat 2.0' },
    { id: 'longcat-2.5', name: 'LongCat-2.5' },
    { id: 'minimax-m3.1-flash', name: 'MiniMax M3.1 Flash' },
    { id: 'minimax-m4', name: 'MiniMax M4' },
    { id: 'qwen3.8-flash', name: 'Qwen 3.8 Flash' },
    { id: 'qwen3.8-max', name: 'Qwen3.8 Max' },
    { id: 'ergo-1.0', name: 'Ergo 1.0' },
    { id: 'amazon-ergo', name: 'Amazon Ergo' },
];

const topName = (query: string): string | undefined => rankModels(MODELS, query)[0]?.name;
const names = (query: string): string[] => rankModels(MODELS, query).map((m) => m.name);

describe('rankModels', () => {
    it('returns every model in original order for a blank query', () => {
        expect(names('')).toEqual(MODELS.map((m) => m.name));
        expect(names('   ')).toEqual(MODELS.map((m) => m.name));
    });

    it('matches version tokens written with or without a separator', () => {
        expect(topName('v4.1 flash')).toBe('DeepSeek V4.1 Flash 1017');
        expect(topName('v41flash')).toBe('DeepSeek V4.1 Flash 1017');
        expect(topName('glm53flash')).toBe('GLM-5.3-Flash');
        expect(topName('longcat 25')).toBe('LongCat-2.5');
    });

    it('matches every word regardless of word order', () => {
        expect(topName('flash v4')).toBe('DeepSeek V4 Flash');
        expect(topName('v4.1 flash')).toBe('DeepSeek V4.1 Flash 1017');
        expect(topName('luna gpt')).toBe('GPT-6 Luna');
    });

    it('tolerates small typos inside a word', () => {
        expect(names('deepeek')).toContain('DeepSeek V4 Flash');
        expect(names('qwn')).toContain('Qwen 3.8 Flash');
        expect(names('flash deepeek')).toContain('DeepSeek V4 Flash');
    });

    it('ranks the exact single-token name above the compound name', () => {
        expect(topName('ergo')).toBe('Ergo 1.0');
    });

    it('returns an empty list when nothing matches', () => {
        expect(rankModels(MODELS, 'zzzz-nonexistent')).toEqual([]);
    });

    it('ranks an exact word above an incidental mid-word match', () => {
        const models = [
            { id: 'lunalight-1', name: 'Lunalight 1' },
            { id: 'gpt-6-luna', name: 'GPT-6 Luna' },
        ];
        expect(rankModels(models, 'luna')[0]?.name).toBe('GPT-6 Luna');
    });

    it('matches decimal version queries with or without the letter v and dots', () => {
        const models = [
            { id: 'glm-5.4', name: 'GLM-5.4' },
            { id: 'glm-5.4-flash', name: 'GLM-5.4 Flash' },
            { id: 'hy4.1-flash', name: 'Hy4.1 flash' },
            { id: 'deepseek-v4.1-flash-1214', name: 'DeepSeek V4.1 Flash 1214' },
            { id: 'minimax-m3.1-flash', name: 'MiniMax M3.1 Flash' },
            { id: 'deepseek-v4-flash', name: 'DeepSeek V4 Flash' },
        ];
        expect(rankModels(models, '4.1').map((m) => m.name)).toEqual(['Hy4.1 flash', 'DeepSeek V4.1 Flash 1214']);
        expect(
            rankModels(models, '4.1 flash')
                .map((m) => m.name)
                .sort(),
        ).toEqual(['DeepSeek V4.1 Flash 1214', 'Hy4.1 flash']);
        expect(rankModels(models, '41').map((m) => m.name)).toContain('DeepSeek V4.1 Flash 1214');
        expect(
            rankModels(models, '5.4')
                .map((m) => m.name)
                .sort(),
        ).toEqual(['GLM-5.4', 'GLM-5.4 Flash']);
        expect(rankModels(models, '5.4 flash').map((m) => m.name)).toEqual(['GLM-5.4 Flash']);
    });

    it('ignores punctuation-only query words instead of matching everything', () => {
        expect(scoreModelName('.', 'GLM-5.4')).toBeLessThanOrEqual(0);
        expect(scoreModelName('4.1 .', 'GLM-5.4')).toBeLessThanOrEqual(0);
    });

    it('is case insensitive', () => {
        expect(topName('GLM')).toBe('GLM-5.4');
    });
});

describe('scoreModelName', () => {
    it('gives the highest score to an exact name match', () => {
        expect(scoreModelName('glm-5.4', 'GLM-5.4')).toBeGreaterThan(scoreModelName('glm', 'GLM-5.4'));
    });

    it('scores a zero or negative value when a query word matches nothing', () => {
        expect(scoreModelName('glm zebra', 'GLM-5.4')).toBeLessThanOrEqual(0);
    });
});
