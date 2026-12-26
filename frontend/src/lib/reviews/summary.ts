import type { ReviewSummary, ReviewYearGoal } from '#lib/api/reviews.js';
import { moods } from '#lib/moods.js';

/** The mood closest to an average. */
export function moodOf(average: number | null) {
	if (average === null) return undefined;
	return moods.find(({ value }) => value === Math.round(average));
}

/** Whether there is nothing to tell about the period. */
export function isQuiet({
	activity,
	mood,
	consistency,
	achievements,
	fulfilledWishes
}: ReviewSummary): boolean {
	const counts = [
		activity.tasksCompleted,
		activity.milestonesCompleted,
		activity.goalsCompleted,
		activity.notesCreated,
		mood.daysRecorded,
		consistency.scheduled,
		achievements.count,
		fulfilledWishes.count
	];
	return counts.every((count) => count === 0);
}

type Item = { id: string; title: string; date?: string };
/** `more` counts those that the backend left out of the list. */
export type ItemList = { items: Item[]; more: number };

const listOf = (count: number, items: Item[]): ItemList => ({ items, more: count - items.length });

/**
 * What was reached in the period. Finishing a goal, or a milestone worth celebrating, also makes an
 * achievement with the same title, and that is only named once.
 */
export function reachedLists({ activity, achievements, fulfilledWishes }: ReviewSummary) {
	const named = achievements.items.map(({ title }) => title);
	const others = (count: number, items: Item[]) => {
		const kept = items.filter(({ title }) => {
			const index = named.indexOf(title);
			if (index >= 0) named.splice(index, 1);
			return index < 0;
		});
		return listOf(count - (items.length - kept.length), kept);
	};
	return {
		achievements: listOf(achievements.count, achievements.items),
		goals: others(activity.goalsCompleted, activity.completedGoals),
		milestones: others(activity.milestonesCompleted, activity.completedMilestones),
		wishes: listOf(fulfilledWishes.count, fulfilledWishes.items)
	};
}

export type YearArea = { id: string; name: string; goals: ReviewYearGoal[] };

export function yearGoalsByArea(goals: ReviewYearGoal[]): YearArea[] {
	const areas: YearArea[] = [];
	for (const goal of goals) {
		const area = areas.find(({ id }) => id === goal.areaId);
		if (area) area.goals.push(goal);
		else areas.push({ id: goal.areaId, name: goal.areaName, goals: [goal] });
	}
	return areas;
}
