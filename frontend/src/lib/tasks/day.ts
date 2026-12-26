import type { Focus, OccurrencePlan, OccurrenceStatus, Task, TaskDay } from '#lib/api/tasks.js';
import { formatNearDay } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';

/** The backend refuses more than this. */
export const MAX_FOCUS = 3;

export type DayItem = {
	task: Task;
	/**
	 * The date that names the occurrence which is completed or skipped, also after it was moved.
	 * Null for a task that does not recur on the day.
	 */
	occurrenceDate: string | null;
	status: OccurrenceStatus;
	/** Of the occurrence, or else of the task itself. */
	plan?: OccurrencePlan | null;
};

export function dayItemKey({
	task,
	occurrenceDate
}: Pick<DayItem, 'task' | 'occurrenceDate'>): string {
	return occurrenceDate === null ? task.id : `${task.id}/${occurrenceDate}`;
}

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
	const occurrences = day.occurrences.map(({ task, date, status, plan }) => ({
		task,
		occurrenceDate: date,
		status,
		plan
	}));
	const preferred = new Map<string, DayItem>();
	for (const item of occurrences) {
		// Focus names a task, so use the open occurrence when it has more than one here, or else
		// the one of the day, which is the one to open again.
		const chosen = preferred.get(item.task.id);
		const better = item.status === 'open' || item.occurrenceDate === day.date;
		if (!chosen || (chosen.status !== 'open' && better)) preferred.set(item.task.id, item);
	}
	const listed = new Set<string>();

	function item(task: Task): DayItem {
		// A task that no longer recurs keeps the occurrences that were done, but they say nothing
		// about the task itself.
		const occurrence = task.recurrenceRule === null ? undefined : preferred.get(task.id);
		if (occurrence) return occurrence;
		const status = task.completedAt ? 'done' : 'open';
		return { task, occurrenceDate: null, status, plan: task.plan };
	}

	function rest(items: Iterable<DayItem>): DayItem[] {
		return [...items].filter((item) => {
			const key = dayItemKey(item);
			return !listed.has(key) && listed.add(key);
		});
	}

	const focus = rest(day.focus.map(item));
	const overdue = rest(day.overdueTasks.map(item));
	const due = rest([...day.dueTasks, ...day.plannedTasks].map(item));
	const completed = rest(day.completedTasks.map(item));
	const remaining = occurrences.filter(
		(item) =>
			item.task.recurrenceRule !== null ||
			(!listed.has(item.task.id) && preferred.get(item.task.id) === item)
	);
	const today = [...due, ...rest(remaining)];
	return {
		focus,
		overdue,
		open: today.filter(({ status }) => status === 'open'),
		closed: [...today.filter(({ status }) => status !== 'open'), ...completed]
	};
}

/** For example "09.30". */
export const clockText = (time: string | null) => time?.replace(':', '.') ?? '';

/** The hours of a task on this day, and from which day it was moved here. */
export function dayWords({ occurrenceDate, plan }: DayItem, date: string): string[] {
	if (plan?.date !== date) return [];
	const words: string[] = [];
	if (plan.startTime !== null) {
		const [start, end] = [clockText(plan.startTime), clockText(plan.endTime)];
		words.push(m.today_calendar_hours({ start, end }));
	}
	if (occurrenceDate !== null && occurrenceDate !== date) {
		words.push(m.today_calendar_moved({ date: formatNearDay(occurrenceDate, date) }));
	}
	return words;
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
