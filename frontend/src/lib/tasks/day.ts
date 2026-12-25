import type { OccurrenceStatus, Task, TaskDay } from '#lib/api/tasks.js';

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
	const occurrences = new Map(day.occurrences.map((one) => [one.task.id, one]));
	const listed = new Set(day.focus.map((task) => task.id));

	function item(task: Task): DayItem {
		const occurrence = occurrences.get(task.id);
		if (occurrence) {
			return { task, occurrenceDate: occurrence.date, status: occurrence.status };
		}
		return { task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' };
	}

	function rest(tasks: Task[]): DayItem[] {
		const items = tasks.filter((task) => !listed.has(task.id)).map(item);
		for (const { task } of items) listed.add(task.id);
		return items;
	}

	const focus = day.focus.map(item);
	const overdue = rest(day.overdueTasks);
	const today = rest([...day.dueTasks, ...day.occurrences.map((one) => one.task)]);
	const completed = rest(day.completedTasks);
	return {
		focus,
		overdue,
		open: today.filter(({ status }) => status === 'open'),
		closed: [...today.filter(({ status }) => status !== 'open'), ...completed]
	};
}
