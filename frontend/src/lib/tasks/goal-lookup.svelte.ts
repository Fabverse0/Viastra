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
			const { goals } = await listGoals({}, { signal });
			const details = await Promise.all(goals.map(({ id }) => getGoal(id, { signal })));
			for (const goal of details) {
				for (const { id } of goal.milestones) this.#goals.set(id, goal);
			}
		} catch {
			// What was known stays. The next reload tries again.
		}
		if (signal.aborted) return;
		// Of a goal in the archive, or the request failed. The task is shown without an area then.
		for (const id of wanted) if (!this.#goals.has(id)) this.#goals.set(id, undefined);
	}
}
