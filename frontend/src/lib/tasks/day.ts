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
	const occurrences = new Map<string, DayItem>();
	for (const { task, date, status, plan } of day.occurrences) {
		// A task is rarely here twice, and then at most one of them is open. That one is asked for.
		if (occurrences.get(task.id)?.status === 'open') continue;
		occurrences.set(task.id, { task, occurrenceDate: date, status, plan });
	}
	const listed = new Set<string>();

	function item(task: Task): DayItem {
		// A task that no longer recurs keeps the occurrences that were done, but they say nothing
		// about the task itself.
		const occurrence = task.recurrenceRule === null ? undefined : occurrences.get(task.id);
		if (occurrence) return occurrence;
		const status = task.completedAt ? 'done' : 'open';
		return { task, occurrenceDate: null, status, plan: task.plan };
	}

	function rest(items: Iterable<DayItem>): DayItem[] {
		return [...items].filter(({ task }) => !listed.has(task.id) && listed.add(task.id));
	}

	const focus = rest(day.focus.map(item));
	const overdue = rest(day.overdueTasks.map(item));
	const due = rest([...day.dueTasks, ...day.plannedTasks].map(item));
	const completed = rest(day.completedTasks.map(item));
	const today = [...due, ...rest(occurrences.values())];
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
