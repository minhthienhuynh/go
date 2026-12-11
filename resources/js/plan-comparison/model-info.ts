import { formatUsd } from './format-usd';
import type { EnrichedModelRow, PlanFunding } from './normalize';
import type { PlanComparisonPlanMeta } from './plan-colors';
import type { AIModel, ModelPricing } from './types';

export interface ModelInfoField {
    label: string;
    value: string;
}

export interface PlanFundingField extends ModelInfoField {
    plan: PlanComparisonPlanMeta;
}

/** `1000000` -> `1M`, `200000` -> `200K`, `1048576` -> `1.05M` (3 significant digits). */
export function formatTokenCount(value: number): string {
    if (value >= 1_000_000) return `${Number((value / 1_000_000).toPrecision(3))}M`;
    if (value >= 1_000) return `${Number((value / 1_000).toPrecision(3))}K`;
    return String(value);
}

function isFloatArtifact(value: number): boolean {
    if (!Number.isFinite(value)) return false;
    const s = String(Math.abs(value));
    if (s.includes('e') || s.includes('E')) return false;
    const core = s.replace('.', '').replace(/^0+/, '').replace(/0+$/, '');
    return core.length > 10;
}

/**
 * Display form for a model number: cleans float artifacts to 2 decimals
 * (`3.5999999999999996` -> `3.6`) while preserving precise finite values
 * like `0.003` or `0.003625`. Never collapses a non-zero value to `0`.
 */
export function displayNumber(value: number): string {
    if (isFloatArtifact(value)) {
        const rounded = Number(value.toFixed(2));
        if (rounded !== 0) return String(rounded);
    }
    return String(value);
}

const tooltipDateFormat = new Intl.DateTimeFormat('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    timeZone: 'UTC',
});

export function formatDate(value: string): string {
    const ms = Date.parse(value);
    return Number.isNaN(ms) ? value : tooltipDateFormat.format(new Date(ms));
}

function capsValue(model: AIModel): ModelInfoField | null {
    const labels = [
        model.supports_text ? 'Text' : null,
        model.supports_vision ? 'Vision' : null,
        model.supports_reasoning ? 'Reasoning' : null,
    ].filter((entry): entry is string => entry != null);
    return labels.length ? { label: 'Caps', value: labels.join(', ') } : null;
}

function priceField(label: string, value: number | null | undefined): ModelInfoField | null {
    if (value == null || value <= 0) return null;
    return { label, value: `$${displayNumber(value)}/1M tokens` };
}

function peakRateField(peak: ModelPricing | null | undefined): ModelInfoField | null {
    if (!peak) return null;
    if (peak.input <= 0 && peak.output <= 0) return null;
    return {
        label: 'Peak rate',
        value: `$${displayNumber(peak.input)} / $${displayNumber(peak.output)} per 1M tokens`,
    };
}

export function modelInfoFields(
    model: AIModel,
    pricing: ModelPricing | null,
    peakPricing: ModelPricing | null = null,
): ModelInfoField[] {
    const candidates: (ModelInfoField | null)[] = [
        model.intelligence_index != null
            ? { label: 'Intelligence', value: displayNumber(model.intelligence_index) }
            : null,
        model.context_window != null ? { label: 'Context', value: formatTokenCount(model.context_window) } : null,
        model.output_limit != null ? { label: 'Output', value: formatTokenCount(model.output_limit) } : null,
        priceField('Input price', pricing?.input),
        priceField('Output price', pricing?.output),
        priceField('Cache read', pricing?.cache_read),
        priceField('Cache write', pricing?.cache_write),
        peakRateField(peakPricing),
        peakPricing?.peak_schedule ? { label: 'Peak hours (UTC)', value: peakPricing.peak_schedule } : null,
        capsValue(model),
        model.release_date ? { label: 'Released', value: formatDate(model.release_date) } : null,
    ];
    return candidates.filter((field): field is ModelInfoField => field != null);
}

const FUNDING_DASH = '—';

function fundingUsd(value: number): string {
    return formatUsd(Number(displayNumber(value)));
}

function fundingValue(funding: PlanFunding | undefined): string {
    if (!funding || funding.credit == null) return FUNDING_DASH;
    const credit = fundingUsd(funding.credit);
    const deal =
        funding.boostMultiple != null && funding.boostMultiple > 1
            ? ` (${displayNumber(funding.boostMultiple)}× deal)`
            : '';
    // Show the effective quota (credit × multiple, e.g. $10 → $20 eff.) next to the funded amount.
    const creditDisplay =
        funding.boostMultiple != null && funding.boostMultiple > 1
            ? `${credit} → ${fundingUsd(funding.credit * funding.boostMultiple)} eff.`
            : credit;
    if (funding.request == null) return `${creditDisplay} · ${FUNDING_DASH} req/mo${deal}`;
    return `${creditDisplay} · ${funding.request.toLocaleString('en-US')} req/mo${deal}`;
}

export function fundingWithPlans(row: EnrichedModelRow, plans: PlanComparisonPlanMeta[]): PlanFundingField[] {
    return plans.map((plan) => ({
        label: plan.label,
        value: fundingValue(row.funding[plan.planId]),
        plan,
    }));
}
