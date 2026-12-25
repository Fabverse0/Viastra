import { SvelteMap } from 'svelte/reactivity';
import { getGoal, listGoals, type Goal } from '#lib/api/goals.js';
import type { Task } from '#lib/api/tasks.js';

/**
 * Finds the goal of a task that belongs to a milestone. Its area follows that goal, but the API
 * only gives the milestone. Loaded once, and only when such a task is on screen.
 */
export class GoalLookup {
	#goals = new SvelteMap<string, Goal | undefined>();

	goalOf = ({ milestoneId }: Task): Goal | undefined =>
		milestoneId === null ? undefined : this.#goals.get(milestoneId);

	areaIdOf = (task: Task): string | undefined =>
		task.areaId ?? this.goalOf(task)?.areaId ?? undefined;

	/** Never fails: without an answer the task is shown without an area. */
	async load(tasks: Task[], signal: AbortSignal): Promise<void> {
		const wanted = tasks.flatMap(({ milestoneId }) => milestoneId ?? []);
		if (wanted.every((id) => this.#goals.has(id))) return;
		try {
			const { goals } = await listGoals({}, { signal });
			const details = await Promise.all(goals.map(({ id }) => getGoal(id, { signal })));
			for (const goal of details) {
				for (const { id } of goal.milestones) this.#goals.set(id, goal);
			}
			// Of a goal in the archive. Asking again would not find it either.
			for (const id of wanted) if (!this.#goals.has(id)) this.#goals.set(id, undefined);
		} catch {
			// The next reload tries again.
		}
	}
}
