import type { Goal } from '#lib/api/goals.js';
import type { LinkedGoal, Wish } from '#lib/api/manifesting.js';
import { isOpen } from '#lib/goals/describe.js';
import { emptyGoalForm, type GoalForm } from '#lib/goals/form.js';
import { formatNumber } from '#lib/numbers.js';

export type WishState = 'open' | 'locked' | 'fulfilled';

/** Something that was bought stays fulfilled, also when its goal is opened again. */
export function wishState({ fulfilledAt, locked }: Wish): WishState {
	if (fulfilledAt !== null) return 'fulfilled';
	return locked ? 'locked' : 'open';
}

export function groupWishes(wishes: Wish[]): Record<WishState, Wish[]> {
	const only = (state: WishState) => wishes.filter((wish) => wishState(wish) === state);
	return { open: only('open'), locked: only('locked'), fulfilled: only('fulfilled') };
}

/** The locked wish whose goal has come furthest. Nothing before one of the goals has progress. */
export function nearestReward(
	wishes: Wish[],
	goals: Goal[]
): { wish: Wish; goal: Goal } | undefined {
	let nearest: { wish: Wish; goal: Goal } | undefined;
	for (const wish of wishes) {
		if (wishState(wish) !== 'locked') continue;
		const goal = goals.find(({ id }) => id === wish.rewardGoal?.id);
		if (!goal?.progress || !isOpen(goal)) continue;
		if (goal.progress > (nearest?.goal.progress ?? 0)) nearest = { wish, goal };
	}
	return nearest;
}

/** Goals that can still be reached, and the linked one whatever became of it. */
export function rewardChoices(
	goals: Goal[],
	current: LinkedGoal | null
): Pick<LinkedGoal, 'id' | 'title' | 'status' | 'archivedAt'>[] {
	const reachable = goals.filter((goal) => isOpen(goal) && goal.archivedAt === null);
	if (!current || reachable.some(({ id }) => id === current.id)) return reachable;
	return [current, ...reachable];
}

/** Only a title, which is all that the Inbox knows. */
export function isBare({ description, url, estimatedPrice, rewardGoal }: Wish): boolean {
	return !description.trim() && url === null && estimatedPrice === null && rewardGoal === null;
}

/** The goal that a wish would become. The price is the amount to save. */
export function promoteForm(wish: Wish, today: string): GoalForm {
	const { title, description, estimatedPrice } = wish;
	const form = { ...emptyGoalForm(today), title, description };
	if (estimatedPrice === null) return form;
	return { ...form, progressType: 'target', targetValue: formatNumber(estimatedPrice) };
}
