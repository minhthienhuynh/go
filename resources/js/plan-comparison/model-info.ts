import { formatUsd } from './format-usd';
import type { EnrichedModelRow, PlanFunding, PlanQuota } from './normalize';
import type { PlanComparisonPlanMeta } from './plan-colors';
import {
    deviceTimeZone,
    deviceTimeZoneLabel,
    formatPeakHoursLocal,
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

function roundFloatNoise(value: number): number {
    if (!isFloatArtifact(value)) return value;
    const decimals = Math.abs(value) < 1 ? 6 : 2;
    const rounded = Number(value.toFixed(decimals));
    return rounded !== 0 ? rounded : value;
}

/**
 * Display form for a model number: cleans float artifacts (>10 meaningful
 * digits) to 6 decimals for sub-dollar token rates and 2 decimals for larger
 * values (`3.5999999999999996` -> `3.6`), while preserving precise finite
 * rates like `0.003` or `0.0015364238410596025` -> `0.001536`.
 */
export function displayNumber(value: number): string {
    return String(roundFloatNoise(value));
}

function displayPriceRate(value: number): string {
    return String(Number(value.toPrecision(6)));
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
    return { label, value: `$${displayPriceRate(value)}/1M tokens` };
}

function peakRateField(peak: ModelPricing | null | undefined): ModelInfoField | null {
    if (!peak) return null;
    if (peak.input <= 0 && peak.output <= 0) return null;
    return {
        label: 'Peak rate',
        value: `$${displayPriceRate(peak.input)} / $${displayPriceRate(peak.output)} per 1M`,
    };
}

function rateSummary(pricing: ModelPricing): string {
    const parts: string[] = [];
    if (pricing.input > 0) parts.push(`$${displayPriceRate(pricing.input)}`);
    if (pricing.output > 0) parts.push(`$${displayPriceRate(pricing.output)}`);
    if (pricing.cache_read > 0) parts.push(`cache $${displayPriceRate(pricing.cache_read)}`);
    if (pricing.cache_write != null && pricing.cache_write > 0) {
        parts.push(`write $${displayPriceRate(pricing.cache_write)}`);
    }
    return parts.length ? `${parts.join(' / ')} per 1M` : '';
}

function hasScheduleCaveat(schedule: string | null): boolean {
    if (!schedule) return false;
    return /;|holiday|except|closed/i.test(schedule);
}

function timeOfDayFields(timeRates: TimeOfDayRates, now: Date, timeZone: string): ModelInfoField[] {
    const peakNow = isPeakAt(timeRates.windows, now);
    const next = nextTransition(timeRates.windows, now);
    const remaining = next ? formatRemaining(next.getTime() - now.getTime()) : null;
    const fields: ModelInfoField[] = [{ label: 'Peak rate', value: rateSummary(timeRates.peak), active: peakNow }];
    if (timeRates.offPeak) {
        fields.push({ label: 'Off-peak rate', value: rateSummary(timeRates.offPeak), active: !peakNow });
    }
    const caveat = hasScheduleCaveat(timeRates.peakSchedule)
        ? ` · ${(timeRates.peakSchedule ?? '').replace(/^[^;]*;\s*/, '')}`
        : '';
    const transition = remaining ? ` (${peakNow ? 'ends' : 'starts'} in ${remaining})` : '';
    fields.push({
        label: 'Peak hours',
        value: `${formatPeakHoursLocal(timeRates.windows, timeZone, now)} (${deviceTimeZoneLabel(timeZone, now)})${transition}${caveat}`,
    });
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

function compactCount(value: number): string {
    if (value >= 1_000_000) return `${Number((value / 1_000_000).toPrecision(3))}M`;
    if (value >= 1_000) return `${Number((value / 1_000).toPrecision(3))}K`;
    return String(Math.round(value));
}

function fundingRequestCompact(funding: PlanFunding, quota: PlanQuota | undefined): string {
    if (funding.request == null) return '';
    if (
        quota?.kind === 'peak-split' &&
        quota.requestFloor != null &&
        quota.requestCeiling != null &&
        quota.requestFloor < quota.requestCeiling
    ) {
        return `${compactCount(quota.requestFloor)}→${compactCount(quota.requestCeiling)} req`;
    }
    return `${compactCount(funding.request)} req`;
}

function fundingCreditValue(funding: PlanFunding): string {
    return fundingUsd(funding.credit ?? 0);
}

function fundingValue(funding: PlanFunding | undefined, quota: PlanQuota | undefined): string {
    if (!funding || funding.credit == null) return FUNDING_DASH;
    const credit = fundingCreditValue(funding);
    const requests = fundingRequestCompact(funding, quota);
    const deal =
        funding.boostMultiple != null && funding.boostMultiple > 1 ? ` (${displayNumber(funding.boostMultiple)}×)` : '';
    return requests ? `${credit} · ${requests}${deal}` : `${credit}${deal}`;
}

export function fundingWithPlans(row: EnrichedModelRow, plans: PlanComparisonPlanMeta[]): PlanFundingField[] {
    return plans.map((plan) => ({
        label: plan.label,
        value: fundingValue(row.funding[plan.planId], row.quota?.[plan.planId]),
        plan,
    }));
}
