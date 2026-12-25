import type { Area } from '#lib/api/areas.js';
import type { Goal, GoalStatus, ProgressType } from '#lib/api/goals.js';
import { formatNumber } from '#lib/numbers.js';
import { m } from '#lib/paraglide/messages.js';

export const statusLabels: Record<GoalStatus, () => string> = {
	active: m.goal_active,
	paused: m.goal_paused,
	completed: m.goal_completed,
	cancelled: m.goal_cancelled
};

/** Active or paused, so that it can still make progress. */
export function isOpen({ status }: Goal): boolean {
	return status === 'active' || status === 'paused';
}

export const progressTypes: { value: ProgressType; label: () => string }[] = [
	{ value: 'auto', label: m.goal_auto },
	{ value: 'target', label: m.goal_target_type },
	{ value: 'manual', label: m.goal_manual }
];

export function areaLabel({ name, archivedAt }: Area): string {
	return archivedAt === null ? name : m.goal_area_archived({ name });
}

/** For example "5,25 km". */
export function describeAmount(value: number, unit: string): string {
	return unit ? `${formatNumber(value)} ${unit}` : formatNumber(value);
}

/** For example "120,5 dari 500 km". Undefined for a goal without a number. */
export function describeCurrent({ currentValue, targetValue, unit }: Goal): string | undefined {
	if (currentValue === null || targetValue === null) return undefined;
	return m.goal_amount({
		current: formatNumber(currentValue),
		target: describeAmount(targetValue, unit)
	});
}

/** For example "24% tercapai, 120,5 dari 500 km". */
export function describeProgress(goal: Goal): string {
	if (goal.progress === null) return m.goal_no_progress();
	const percent = m.goal_percent({ percent: goal.progress });
	const amount = describeCurrent(goal);
	return amount ? `${percent}, ${amount}` : percent;
}
