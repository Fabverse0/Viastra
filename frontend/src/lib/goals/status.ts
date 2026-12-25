import type { Goal, Milestone } from '#lib/api/goals.js';
import { addDays } from '#lib/dates.js';
import type { RingSegment } from '#lib/ui/ring.js';

/**
 * Whether an active goal keeps up with its period, as described in DESIGN.md. "Perlu dilirik",
 * 14 days without progress, is missing: the API does not say when a goal last moved.
 */
export type PlanStatus = 'behind' | 'on_track';

const MAX_POINTS_BEHIND = 10;
const MIN_FORECAST_DAYS = 7;
/** A date further away than a century says nothing. */
const MAX_FORECAST_DAYS = 36_500;

/** Negative for a date that has passed. */
export function daysUntil(date: string, today: string): number {
	return (Date.parse(date) - Date.parse(today)) / 86_400_000;
}

function isRunning({ status, archivedAt, startDate }: Goal, today: string): boolean {
	return status === 'active' && archivedAt === null && startDate <= today;
}

/** How much of the period is over, from 0 to 100. Rounded down, like the progress. */
export function timePassed({ startDate, endDate }: Goal, today: string): number {
	const length = daysUntil(endDate, startDate) + 1;
	const share = Math.floor((daysUntil(today, startDate) * 100) / length);
	return Math.min(100, Math.max(0, share));
}

/** Undefined for a goal that is not running, or that has nothing to measure yet. */
export function planStatus(goal: Goal, today: string): PlanStatus | undefined {
	if (!isRunning(goal, today)) return undefined;
	// Everything is done, so only the user still has to say that the goal is achieved.
	if (goal.progress === 100) return 'on_track';
	if (goal.endDate < today) return 'behind';
	if (goal.progress === null) return undefined;
	return timePassed(goal, today) - goal.progress > MAX_POINTS_BEHIND ? 'behind' : 'on_track';
}

/** When a goal with a number gets there at the average per day so far. An estimate. */
export function forecast(goal: Goal, today: string): string | undefined {
	const { currentValue, targetValue, startDate } = goal;
	if (!isRunning(goal, today) || !currentValue || targetValue === null) return undefined;
	const passed = daysUntil(today, startDate);
	const left = targetValue - currentValue;
	if (passed < MIN_FORECAST_DAYS || left <= 0) return undefined;
	// Today counts too, because what was recorded today is in the sum.
	const days = Math.ceil((left * (passed + 1)) / currentValue - 1e-6);
	return days > MAX_FORECAST_DAYS ? undefined : addDays(today, days);
}

/** The goal that needs a look most comes first. */
export function byAttention<G extends Goal>(goals: G[], today: string): G[] {
	const weight = (goal: G) => {
		if (!isRunning(goal, today)) return -300;
		const late = goal.endDate < today && goal.progress !== 100;
		// Nothing to measure yet, so nothing that needs a look.
		if (goal.progress === null && !late) return -200;
		const behind = timePassed(goal, today) - (goal.progress ?? 0);
		return late ? behind + 200 : behind;
	};
	return goals.toSorted(
		(one, other) => weight(other) - weight(one) || daysUntil(one.endDate, other.endDate)
	);
}

/**
 * One segment per milestone. The current one is marked as a whole, because the API does not say
 * how far a single milestone is.
 */
export function ringSegments(milestones: Milestone[]): RingSegment[] {
	const shown = milestones.filter(({ archivedAt }) => archivedAt === null);
	const current = shown.findIndex(({ completedAt }) => completedAt === null);
	return shown.map(({ completedAt }, index) => ({
		done: completedAt !== null,
		progress: index === current ? 100 : 0
	}));
}
