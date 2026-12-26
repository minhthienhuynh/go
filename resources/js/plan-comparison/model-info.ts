import { formatUsd } from './format-usd';
import type { EnrichedModelRow, PlanFunding } from './normalize';
import type { PlanComparisonPlanMeta } from './plan-colors';
import {
    deviceTimeZone,
    deviceTimeZoneLabel,
    formatPeakHoursLocal,
    formatPeakHoursUTC,
    formatRemaining,
    isPeakAt,
    nextTransition,
} from './pricing-schedule';
import type { AIModel, ModelPricing, PricingWindow } from './types';

export interface ModelInfoField {
    label: string;
    value: string;
    active?: boolean;
}

export interface ModelInfoOptions {
    now?: Date;
    timeZone?: string;
}

export interface TimeOfDayRates {
    peak: ModelPricing;
    offPeak: ModelPricing | null;
    windows: PricingWindow[];
    peakSchedule: string | null;
}

export interface ModelPricingPairLike {
    standard: ModelPricing | null;
    peak: ModelPricing | null;
    offPeak: ModelPricing | null;
}

/**
 * Resolve the peak/off-peak pair from the row that owns `peak_windows`:
 * the `peak` row for most providers, the `standard` row for Token Harbor
 * (whose standard price is its peak price).
 */
export function resolveTimeOfDayRates(pair: ModelPricingPairLike | null | undefined): TimeOfDayRates | null {
    const peakWindows = pair?.peak?.peak_windows ?? [];
    if (pair?.peak && peakWindows.length > 0) {
        return {
            peak: pair.peak,
            offPeak: pair.standard ?? pair.offPeak ?? null,
            windows: peakWindows,
            peakSchedule: pair.peak.peak_schedule ?? null,
        };
    }
    const standardWindows = pair?.standard?.peak_windows ?? [];
    if (pair?.standard && standardWindows.length > 0) {
        return {
            peak: pair.standard,
            offPeak: pair.offPeak ?? null,
            windows: standardWindows,
            peakSchedule: pair.standard.peak_schedule ?? null,
        };
    }
    return null;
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
        value: `$${displayNumber(peak.input)} / $${displayNumber(peak.output)} per 1M`,
    };
}

function rateSummary(pricing: ModelPricing): string {
    const parts: string[] = [];
    if (pricing.input > 0) parts.push(`$${displayNumber(pricing.input)}`);
    if (pricing.output > 0) parts.push(`$${displayNumber(pricing.output)}`);
    if (pricing.cache_read > 0) parts.push(`cache $${displayNumber(pricing.cache_read)}`);
    if (pricing.cache_write != null && pricing.cache_write > 0) {
        parts.push(`write $${displayNumber(pricing.cache_write)}`);
    }
    return parts.length ? `${parts.join(' / ')} per 1M` : '';
}

function timeOfDayFields(timeRates: TimeOfDayRates, now: Date, timeZone: string): ModelInfoField[] {
    const peakNow = isPeakAt(timeRates.windows, now);
    const next = nextTransition(timeRates.windows, now);
    const remaining = next ? formatRemaining(next.getTime() - now.getTime()) : null;
    const nowValue = peakNow
        ? remaining
            ? `Peak · ends in ${remaining}`
            : 'Peak'
        : remaining
          ? `Off-peak · peak in ${remaining}`
          : 'Off-peak';

    const fields: ModelInfoField[] = [
        { label: 'Now', value: nowValue },
        { label: 'Peak rate', value: rateSummary(timeRates.peak), active: peakNow },
        {
            label: 'Peak hours',
            value: `${formatPeakHoursLocal(timeRates.windows, timeZone, now)} (${deviceTimeZoneLabel(timeZone, now)})`,
        },
    ];
    if (timeZone !== 'UTC') {
        const utcValue = timeRates.peakSchedule?.trim() || formatPeakHoursUTC(timeRates.windows);
        fields.push({
            label: 'Peak hours (UTC)',
            value: utcValue.replace(/^Daily /, ''),
        });
    }
    if (timeRates.offPeak) {
        fields.push(
            { label: 'Off-peak rate', value: rateSummary(timeRates.offPeak), active: !peakNow },
            { label: 'Off-peak hours', value: 'All other times' },
        );
    }
    return fields.filter((field) => field.value !== '');
}

export function modelInfoFields(
    model: AIModel,
    pricing: ModelPricing | null,
    peakPricing: ModelPricing | null = null,
    timeRates: TimeOfDayRates | null = null,
    options: ModelInfoOptions = {},
): ModelInfoField[] {
    const priceFields: (ModelInfoField | null)[] = timeRates
        ? timeOfDayFields(timeRates, options.now ?? new Date(), options.timeZone ?? deviceTimeZone())
        : [
              priceField('Input price', pricing?.input),
              priceField('Output price', pricing?.output),
              priceField('Cache read', pricing?.cache_read),
              priceField('Cache write', pricing?.cache_write),
              peakRateField(peakPricing),
              peakPricing?.peak_schedule ? { label: 'Peak hours (UTC)', value: peakPricing.peak_schedule } : null,
          ];
    const candidates: (ModelInfoField | null)[] = [
        model.intelligence_index != null
            ? { label: 'Intelligence', value: displayNumber(model.intelligence_index) }
            : null,
        model.context_window != null ? { label: 'Context', value: formatTokenCount(model.context_window) } : null,
        model.output_limit != null ? { label: 'Output', value: formatTokenCount(model.output_limit) } : null,
        ...priceFields,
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
    if (funding.request == null) return `${credit} · ${FUNDING_DASH} req/mo${deal}`;
    return `${credit} · ${funding.request.toLocaleString('en-US')} req/mo${deal}`;
}

export function fundingWithPlans(row: EnrichedModelRow, plans: PlanComparisonPlanMeta[]): PlanFundingField[] {
    return plans.map((plan) => ({
        label: plan.label,
        value: fundingValue(row.funding[plan.planId]),
        plan,
    }));
}
