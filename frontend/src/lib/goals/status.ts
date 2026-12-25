import type { Goal, Milestone } from '#lib/api/goals.js';
import { addDays, currentDay, daysBetween } from '#lib/dates.js';
import type { RingSegment } from '#lib/ui/ring.js';

/** Whether an active goal keeps up with its period, as described in DESIGN.md. */
export type PlanStatus = 'behind' | 'attention' | 'on_track';

const MAX_POINTS_BEHIND = 10;
const MAX_IDLE_DAYS = 13;
const MIN_FORECAST_DAYS = 7;
/** A date further away than a century says nothing. */
const MAX_FORECAST_DAYS = 36_500;

function isRunning({ status, archivedAt, startDate }: Goal, today: string): boolean {
	return status === 'active' && archivedAt === null && startDate <= today;
}

/** How much of the period is over, from 0 to 100. Rounded down, like the progress. */
export function timePassed({ startDate, endDate }: Goal, today: string): number {
	const length = daysBetween(startDate, endDate) + 1;
	const share = Math.floor((daysBetween(startDate, today) * 100) / length);
	return Math.min(100, Math.max(0, share));
}

/** How many days ago the goal last moved, or started when it did not move since. */
export function daysIdle(
	{ lastProgressAt, startDate }: Goal,
	today: string,
	timeZone: string
): number {
	const moved = lastProgressAt ? currentDay(timeZone, new Date(lastProgressAt)) : startDate;
	return daysBetween(moved > startDate ? moved : startDate, today);
}

/** Undefined for a goal that is not running, or that has nothing to measure yet. */
export function planStatus(goal: Goal, today: string, timeZone: string): PlanStatus | undefined {
	if (!isRunning(goal, today)) return undefined;
	// Everything is done, so only the user still has to say that the goal is achieved.
	if (goal.progress === 100) return 'on_track';
	if (goal.endDate < today) return 'behind';
	if (goal.progress === null) return undefined;
	if (timePassed(goal, today) - goal.progress > MAX_POINTS_BEHIND) return 'behind';
	// The API does not know when a percentage was set by hand, so silence proves nothing there.
	if (goal.progressType === 'manual') return 'on_track';
	return daysIdle(goal, today, timeZone) > MAX_IDLE_DAYS ? 'attention' : 'on_track';
}

/** When a goal with a number gets there at the average per day so far. An estimate. */
export function forecast(goal: Goal, today: string): string | undefined {
	const { currentValue, targetValue, startDate } = goal;
	if (!isRunning(goal, today) || !currentValue || targetValue === null) return undefined;
	const passed = daysBetween(startDate, today);
	const left = targetValue - currentValue;
	if (passed < MIN_FORECAST_DAYS || left <= 0) return undefined;
	// Today counts too, because what was recorded today is in the sum.
	const days = Math.ceil((left * (passed + 1)) / currentValue - 1e-6);
	return days > MAX_FORECAST_DAYS ? undefined : addDays(today, days);
}

/** The goal that needs a look most comes first. */
export function byAttention<G extends Goal>(goals: G[], today: string, timeZone: string): G[] {
	const ranks = { behind: 4, attention: 3, on_track: 2 };
	const weigh = (goal: G): [rank: number, amount: number] => {
		if (!isRunning(goal, today)) return [0, 0];
		const status = planStatus(goal, today, timeZone);
		// Nothing to measure yet, so nothing that needs a look.
		if (!status) return [1, 0];
		if (status === 'attention') return [ranks.attention, daysIdle(goal, today, timeZone)];
		const points = timePassed(goal, today) - (goal.progress ?? 0);
		return [status === 'behind' && goal.endDate < today ? 5 : ranks[status], points];
	};
	return goals
		.map((goal) => ({ goal, weight: weigh(goal) }))
		.toSorted(
			(one, other) =>
				other.weight[0] - one.weight[0] ||
				other.weight[1] - one.weight[1] ||
				daysBetween(other.goal.endDate, one.goal.endDate)
		)
		.map(({ goal }) => goal);
}

/** One segment per milestone, each with its own share. */
export function ringSegments(milestones: Milestone[]): RingSegment[] {
	return milestones
		.filter(({ archivedAt }) => archivedAt === null)
		.map(({ completedAt, progress }) => ({ done: completedAt !== null, progress }));
}
