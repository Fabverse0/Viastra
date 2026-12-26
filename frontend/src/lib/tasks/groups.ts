import type { Area } from '#lib/api/areas.js';
import type { Task, TaskDay } from '#lib/api/tasks.js';
import { addDays, daysBetween, formatNearDay } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import type { DayItem } from './day';

export type AreaGroup = { area: Area | undefined; items: DayItem[] };

/** Whether a row still stands among the open ones. A task that was just ticked waits there. */
export type StillOpen = (item: DayItem) => boolean;

export const openFirst = (items: DayItem[], stillOpen: StillOpen): DayItem[] => [
	...items.filter(stillOpen),
	...items.filter((item) => !stillOpen(item))
];

/** In the order of the areas, and tasks without an area last. */
export function groupByArea(
	items: DayItem[],
	areas: Area[],
	areaOf: (task: Task) => Area | undefined,
	stillOpen: StillOpen
): AreaGroup[] {
	const groups = [...areas, undefined].map((area) => ({
		area,
		items: openFirst(
			items.filter(({ task }) => areaOf(task)?.id === area?.id),
			stillOpen
		)
	}));
	return groups.filter((group) => group.items.length > 0);
}

/** Two cards with one task that follow each other share a row. The others take a whole one. */
export function pairShort(groups: AreaGroup[]): boolean[] {
	const short = groups.map(({ items }) => items.length === 1);
	const half = groups.map(() => false);
	for (let index = 0; index + 1 < groups.length; index++) {
		if (short[index] && short[index + 1]) {
			half[index] = half[index + 1] = true;
			index++;
		}
	}
	return half;
}

export type DateGroup = {
	key: string;
	title: string;
	late?: boolean;
	items: DayItem[];
};

/** The columns of the task page: today, tomorrow, the week after it, and everything else. */
export function groupByDate(tasks: Task[], day: TaskDay): DateGroup[][] {
	const today = day.date;
	const tomorrow = addDays(today, 1);
	const occurrences = new Map<string, TaskDay['occurrences'][number]>();
	for (const one of day.occurrences) {
		if (occurrences.get(one.task.id)?.status !== 'open') occurrences.set(one.task.id, one);
	}
	const groups = new Map<string, DayItem[]>();
	const add = (key: string, item: DayItem) => groups.set(key, [...(groups.get(key) ?? []), item]);

	for (const task of tasks) {
		const occurrence = task.recurrenceRule === null ? undefined : occurrences.get(task.id);
		if (occurrence?.status === 'open') {
			add(today, { task, occurrenceDate: occurrence.date, status: 'open' });
			continue;
		}
		const item: DayItem = { task, occurrenceDate: null, status: 'open' };
		if (task.recurrenceRule !== null) add('repeat', item);
		else if (task.dueDate === null) add('none', item);
		else add(task.dueDate < today ? 'late' : task.dueDate, item);
	}

	const take = (key: string, title: string, late = false): DateGroup[] => {
		const items = groups.get(key);
		return items ? [{ key, title, late, items }] : [];
	};
	const dates = [...groups.keys()].filter((key) => key > tomorrow && /^\d/.test(key)).sort();
	const named = (keys: string[]) => keys.flatMap((key) => take(key, formatNearDay(key, today)));
	const near = (date: string) => daysBetween(today, date) <= 7;
	const late = take('late', m.task_group_late(), true).map((group) => ({
		...group,
		items: group.items.toSorted((one, other) =>
			(one.task.dueDate ?? '').localeCompare(other.task.dueDate ?? '')
		)
	}));
	return [
		[...late, ...take(today, m.task_group_today())],
		take(tomorrow, m.task_group_tomorrow()),
		named(dates.filter(near)),
		[
			...named(dates.filter((date) => !near(date))),
			...take('none', m.task_group_none()),
			...take('repeat', m.task_group_repeat())
		]
	].filter((column) => column.length > 0);
}

/**
 * Adds the open tasks of today and the late ones to a list that was loaded in part. The backend
 * sorts by the last change, so the oldest tasks would be the ones that are missing.
 */
export function withDay(tasks: Task[], day: TaskDay, belongs: (task: Task) => boolean): Task[] {
	const urgent = [
		...day.overdueTasks,
		...day.dueTasks.filter(({ completedAt }) => completedAt === null),
		...day.occurrences.filter(({ status }) => status === 'open').map(({ task }) => task)
	];
	const missing = new Map(urgent.filter(belongs).map((task) => [task.id, task]));
	for (const { id } of tasks) missing.delete(id);
	return [...tasks, ...missing.values()];
}
