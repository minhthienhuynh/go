/**
 * Tiny fuzzy search for the model list.
 *
 * Model names mix words and version numbers with or without separators
 * (`GLM-5.3-Flash`, `Qwen3.8 Max`), so both sides are reduced to ordered
 * ordinal tokens: letters stay whole, versions keep both their full dotted token
 * (`4.1`) and its dot-split parts (`4`, `1`).
 */
export interface SearchableModel {
    id: string;
    name: string;
}

const WORD_SPLIT_RE = /[^a-z0-9.]+/;
const ORDINAL_SPLIT_RE = /[a-z]+|\d+(?:\.\d+)*/g;

const compact = (value: string): string => value.toLowerCase().replace(/[^a-z0-9]/g, '');

function ordinalTokens(value: string): string[] {
    return value
        .toLowerCase()
        .split(WORD_SPLIT_RE)
        .flatMap((chunk) => chunk.match(ORDINAL_SPLIT_RE) ?? [])
        .flatMap((part) => {
            if (/^[a-z]+$/.test(part)) return [part];
            const parts = part.split('.').filter(Boolean);
            // Keep the full version token ("4.1") alongside its parts ("4", "1").
            return parts.length > 1 ? [part, ...parts] : parts;
        });
}

function wordsOf(value: string): string[] {
    return value.toLowerCase().split(WORD_SPLIT_RE).filter(Boolean);
}

/** Query letters appear in `token` in order, skipping at most one run of characters. */
function isSubsequenceWithin(query: string, token: string): boolean {
    let matched = 0;
    let gap = 0;
    for (let i = 0; i < token.length && matched < query.length; i++) {
        if (token[i] === query[matched]) {
            matched++;
            gap = 0;
        } else if (matched > 0 && ++gap > 1) {
            return false;
        }
    }
    return matched === query.length;
}

function tokenScore(query: string, token: string): number {
    if (token === query) return 60;
    if (token.startsWith(query)) return 40;
    if (query.length >= 2 && token.includes(query)) return 20;
    if (query.length >= 3 && isSubsequenceWithin(query, token)) return 10;
    return 0;
}

/** Name-wide containment for queries typed without separators; never beats a word match. */
function joinedScore(query: string, nameCompact: string): number {
    if (query.length < 3) return 0;
    if (nameCompact.startsWith(query)) return 20;
    return nameCompact.includes(query) ? 15 : 0;
}

function digitVersionForms(digits: string): string[] | null {
    if (!/^\d+(?:\.\d+)*$/.test(digits)) return null;
    const compactDigits = digits.replace(/\./g, '');
    if (digits.includes('.')) return Array.from(new Set([compactDigits, digits]));
    if (compactDigits.length === 2)
        return Array.from(new Set([compactDigits, `${compactDigits[0]}.${compactDigits[1]}`]));
    return [compactDigits];
}

/** A word plus the version spellings it may stand for: "4.1" -> ["41", "4.1"], "v41" -> ["v41", "41", "4.1"]. */
function wordForms(word: string): string[] {
    const clean = word.toLowerCase().replace(/^\.+|\.+$/g, '');
    if (!/[a-z0-9]/.test(clean)) return [];
    if (clean.startsWith('v')) {
        const vf = digitVersionForms(clean.slice(1));
        if (vf) return Array.from(new Set([clean, ...vf, ...vf.map((form) => `v${form}`)]));
        return [clean];
    }
    return digitVersionForms(clean) ?? [clean];
}

/**
 * Scores how well `query` describes `name`. Higher is better; 0 or less means
 * the name does not match and should be hidden.
 *
 * Each query word is scored as: exact word token (60) > word prefix (40) >
 * word substring (20) > typo/subsequence (10) > joined-name containment (≤20,
 * used for queries typed without separators like "glm53flash").
 */
export function scoreModelName(query: string, name: string): number {
    const queryCompact = compact(query);
    if (!queryCompact) return 0;

    const nameCompact = compact(name);
    if (nameCompact === queryCompact) return 1000;

    const nameTokens = ordinalTokens(name);
    const words = wordsOf(query).filter((word) => /[a-z0-9]/.test(word));
    if (words.length === 0) return 0;

    let total = 0;
    for (const word of words) {
        const forms = wordForms(word);
        let best = 0;
        for (const form of forms) {
            for (const token of nameTokens) {
                const score = tokenScore(form, token);
                if (score > best) best = score;
            }
            // Joined fallback, capped below every token match so it can never
            // outrank a real word hit ("luna" must beat "Lunalight" only via a word).
            best = Math.max(best, Math.min(joinedScore(compact(form), nameCompact), best > 0 ? best : 20));
        }
        if (best === 0) return 0;
        total += best;
    }

    if (total === 0) return 0;
    if (nameCompact.startsWith(queryCompact)) total += words.length === 1 ? 15 : 5;
    return total - name.length / 10;
}

/** Returns the matching models, best match first; a blank query returns the input unchanged. */
export function rankModels<T extends SearchableModel>(models: readonly T[], query: string): T[] {
    if (!compact(query)) return [...models];

    return models
        .map((model) => ({ model, score: scoreModelName(query, model.name) }))
        .filter((entry) => entry.score > 0)
        .sort((a, b) => b.score - a.score)
        .map((entry) => entry.model);
}
