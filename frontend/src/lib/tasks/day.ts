import type { Focus, OccurrenceStatus, Task, TaskDay } from '#lib/api/tasks.js';

/** The backend refuses more than this. */
export const MAX_FOCUS = 3;

export type DayItem = {
	task: Task;
	/** The day whose occurrence is completed or skipped. Null for a task that does not recur on it. */
	occurrenceDate: string | null;
	status: OccurrenceStatus;
};

export type DayPlan = {
	/** In the chosen order, also after they are completed. */
	focus: DayItem[];
	overdue: DayItem[];
	open: DayItem[];
	/** Completed and skipped. */
	closed: DayItem[];
};

/** Puts every task of a day in one place, while the API can name the same task in several lists. */
export function planDay(day: TaskDay): DayPlan {
	const occurrences = new Map(
		day.occurrences.map(({ task, date, status }) => [
			task.id,
			{ task, occurrenceDate: date, status } satisfies DayItem
		])
	);
	const listed = new Set<string>();

	function item(task: Task): DayItem {
		// A task that no longer recurs keeps the occurrences that were done, but they say nothing
		// about the task itself.
		const occurrence = task.recurrenceRule === null ? undefined : occurrences.get(task.id);
		return occurrence ?? { task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' };
	}

	function rest(items: Iterable<DayItem>): DayItem[] {
		return [...items].filter(({ task }) => !listed.has(task.id) && listed.add(task.id));
	}

	const focus = rest(day.focus.map(item));
	const overdue = rest(day.overdueTasks.map(item));
	const due = rest(day.dueTasks.map(item));
	const completed = rest(day.completedTasks.map(item));
	const today = [...due, ...rest(occurrences.values())];
	return {
		focus,
		overdue,
		open: today.filter(({ status }) => status === 'open'),
		closed: [...today.filter(({ status }) => status !== 'open'), ...completed]
	};
}

/** What was completed on the day itself, each task once. */
export function doneTasks(day: TaskDay): Task[] {
	const done = day.occurrences.filter(({ status }) => status === 'done').map(({ task }) => task);
	return [...new Map([...day.completedTasks, ...done].map((task) => [task.id, task])).values()];
}

/** Takes over a focus that was just saved, so that the next change continues from it. */
export function withFocus(day: TaskDay, saved: Focus): TaskDay {
	return saved.date === day.date ? { ...day, focus: saved.focus } : day;
}
