import { SvelteMap } from 'svelte/reactivity';
import { getGoal, listGoals, type Goal } from '#lib/api/goals.js';
import type { Task } from '#lib/api/tasks.js';

/**
 * Finds the goal of a task that belongs to a milestone. Its area follows that goal, but the API
 * only gives the milestone. Do not wait for it: the tasks matter more than these names.
 */
export class GoalLookup {
	#goals = new SvelteMap<string, Goal | undefined>();

	goalOf = ({ milestoneId }: Task): Goal | undefined =>
		milestoneId === null ? undefined : this.#goals.get(milestoneId);

	areaIdOf = (task: Task): string | undefined =>
		task.areaId ?? this.goalOf(task)?.areaId ?? undefined;

	/** Whether the goal of the task is still to come. */
	isLoading = ({ milestoneId }: Task): boolean =>
		milestoneId !== null && !this.#goals.has(milestoneId);

	/** Loads again every time, because a goal can move to another area. Never fails. */
	async load(tasks: Task[], signal: AbortSignal): Promise<void> {
		const wanted = tasks.flatMap(({ milestoneId }) => milestoneId ?? []);
		if (wanted.length === 0) return;
		try {
			const [active, archived] = await Promise.all([
				listGoals({}, { signal }),
				listGoals({ archived: true }, { signal })
			]);
			const details = await Promise.all(
				[...active.goals, ...archived.goals].map(({ id }) => getGoal(id, { signal }))
			);
			if (signal.aborted) return;
			for (const goal of details) {
				for (const { id } of goal.milestones) this.#goals.set(id, goal);
			}
		} catch {
			// What was known stays. The next reload tries again.
		}
		if (signal.aborted) return;
		// A missing goal or failed request leaves the task without a goal label.
		for (const id of wanted) if (!this.#goals.has(id)) this.#goals.set(id, undefined);
	}
}

let current: { userId: string; lookup: GoalLookup } | undefined;

/** Shared by the pages, so that the names are only missing the first time. */
export function goalLookupOf(userId: string): GoalLookup {
	if (current?.userId !== userId) current = { userId, lookup: new GoalLookup() };
	return current.lookup;
}
