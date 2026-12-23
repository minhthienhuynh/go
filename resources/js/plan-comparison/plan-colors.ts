import type { Plan } from './types';

export interface PlanComparisonPlanMeta {
    planId: string;
    providerId: string;
    label: string;
    color: string;
}

export const PLAN_COMPARISON_PLANS: Omit<PlanComparisonPlanMeta, 'providerId'>[] = [
    {
        planId: 'cmd-go',
        label: 'Command Code Go',
        color: 'var(--pc-plan-cmd-go)',
    },
    {
        planId: 'cmd-goat',
        label: 'Command Code GOAT',
        color: 'var(--pc-plan-cmd-goat)',
    },
    {
        planId: 'ok-lite',
        label: 'OpenKodo Lite',
        color: 'var(--pc-plan-ok-lite)',
    },
    {
        planId: 'th-agent',
        label: 'Token Harbor Agent',
        color: 'var(--pc-plan-th-agent)',
    },
    {
        planId: 'vc-pass',
        label: 'Vercel Token Pass',
        color: 'var(--pc-plan-vc-pass)',
    },
    {
        planId: 'oc-go',
        label: 'OpenCode Go',
        color: 'var(--pc-plan-oc-go)',
    },
    {
        planId: 'oc-go-plus',
        label: 'OpenCode Go Plus',
        color: 'var(--pc-plan-oc-go-plus)',
    },
    {
        planId: 'od-go',
        label: 'OpenDesign Go',
        color: 'var(--pc-plan-od-go)',
    },
    {
        planId: 'th-office',
        label: 'Token Harbor Office',
        color: 'var(--pc-plan-th-office)',
    },
    {
        planId: 'ok-go',
        label: 'OpenKodo Go',
        color: 'var(--pc-plan-ok-go)',
    },
];

const FALLBACK_COLORS = ['#0284c7', '#db2777', '#65a30d', '#dc2626'];

const PLAN_BY_ID = new Map(PLAN_COMPARISON_PLANS.map((plan) => [plan.planId, plan]));

export function resolvePlanMeta(plan: Plan, fallbackIndex = 0): PlanComparisonPlanMeta {
    const known = PLAN_BY_ID.get(plan.id);
    if (known) return { ...known, providerId: plan.provider_id };
    return {
        planId: plan.id,
        providerId: plan.provider_id,
        label: plan.name,
        color: FALLBACK_COLORS[fallbackIndex % FALLBACK_COLORS.length]!,
    };
}
