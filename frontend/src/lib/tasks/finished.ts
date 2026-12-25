import type { Task, TaskDay } from '#lib/api/tasks.js';
import type { TimelineItem } from '#lib/api/timeline.js';
import { addDays, dayPosition } from '#lib/dates.js';

export type Finished = { task: Task; at: Date; position: number };

/** What was finished on the day, in order, with its place on the line of the day. */
export function finishedOn(day: TaskDay, timeZone: string): Finished[] {
	const done = [
		...day.completedTasks.map((task) => ({ task, completedAt: task.completedAt })),
		...day.occurrences.filter(({ status }) => status === 'done')
	];
	const unique = new Map(done.map((one) => [one.task.id, one])).values();
	return [...unique]
		.flatMap(({ task, completedAt }) => {
			if (completedAt === null) return [];
			const at = new Date(completedAt);
			return [{ task, at, position: dayPosition(at, timeZone) }];
		})
		.sort((one, other) => one.position - other.position);
}

/** Puts dots together that would lie on top of each other. */
export function clusters(finished: Finished[], room: number): Finished[][] {
	const groups: Finished[][] = [];
	for (const one of finished) {
		const last = groups.at(-1);
		if (last && one.position - last[0].position < room) last.push(one);
		else groups.push([one]);
	}
	return groups;
}

/** Finished tasks for each of the seven days up to today. */
export function countWeek(items: TimelineItem[], today: string) {
	return Array.from({ length: 7 }, (_, index) => {
		const date = addDays(today, index - 6);
		const count = items.filter(({ type, day }) => type === 'task.completed' && day === date).length;
		return { date, count };
	});
}
