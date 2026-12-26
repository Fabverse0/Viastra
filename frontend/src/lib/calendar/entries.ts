import type {
	Calendar,
	CalendarEventItem,
	CalendarTask,
	Deadline
} from '#lib/api/calendar.js';
import { addDays, daysBetween } from '#lib/dates.js';
import { DAY, MIN_BLOCK, minutesInto } from './hours';

type Shared = {
	/** Different for every occurrence, and for a deadline and a plan of the same task. */
	key: string;
	id: string;
	title: string;
	areaId: string | null;
	firstDay: string;
	/** Included. */
	lastDay: string;
	/** Minutes after 03:00 of the first day, up to minutes after 03:00 of that same day. */
	hours: { start: number; end: number } | null;
};

export type EventEntry = Shared & { kind: 'event'; item: CalendarEventItem };
export type TaskEntry = Shared & {
	kind: 'task';
	item: CalendarTask;
	/** Whether it is planned on the very day that it is due. */
	dueToday: boolean;
};
export type DeadlineEntry = Shared & { kind: 'deadline'; item: Deadline };
export type Entry = EventEntry | TaskEntry | DeadlineEntry;

export function eventEntry(item: CalendarEventItem): EventEntry {
	const { id, title, areaId, startDate, endDate } = item;
	const shared = { key: `event ${id} ${item.occurrenceDate ?? ''}`, id, title, areaId };
	if (item.allDay) {
		return { ...shared, kind: 'event', item, firstDay: startDate, lastDay: endDate, hours: null };
	}
	const start = minutesInto(item.startTime);
	const end = Math.max(
		daysBetween(startDate, endDate) * DAY + minutesInto(item.endTime),
		// When the clock shows an hour twice, an end can look earlier than its start.
		start + 1
	);
	return { ...shared, kind: 'event', item, ...span(startDate, start, end) };
}

export function taskEntry(item: CalendarTask, dueToday = false): TaskEntry {
	const { id, title, areaId, date, startTime, endTime } = item;
	const key = `task ${id} ${item.occurrenceDate ?? ''}`;
	const shared = { key, id, title, areaId, kind: 'task' as const, item, dueToday };
	if (startTime === null || endTime === null) {
		return { ...shared, firstDay: date, lastDay: date, hours: null };
	}
	const start = minutesInto(startTime);
	const end = minutesInto(endTime);
	return { ...shared, ...span(date, start, end > start ? end : end + DAY) };
}

function span(firstDay: string, start: number, end: number) {
	const lastDay = addDays(firstDay, Math.floor((end - 1) / DAY));
	return { firstDay, lastDay, hours: { start, end } };
}

function deadlineEntry(item: Deadline): DeadlineEntry {
	const { id, title, areaId, date } = item;
	return {
		key: `deadline ${item.type} ${id}`,
		id,
		title,
		areaId,
		kind: 'deadline',
		item,
		firstDay: date,
		lastDay: date,
		hours: null
	};
}

/** Everything of a period in one list. */
export function collectEntries({ events, tasks, deadlines }: Calendar): Entry[] {
	const dueOn = new Map(deadlines.map((item) => [`${item.type} ${item.id}`, item.date]));
	const planned = tasks.map((item) => taskEntry(item, dueOn.get(`task ${item.id}`) === item.date));
	const shown = new Set(planned.filter(({ dueToday }) => dueToday).map(({ id }) => id));
	return [
		...events.map(eventEntry),
		...planned,
		...deadlines
			.filter(({ type, id }) => type !== 'task' || !shown.has(id))
			.map(deadlineEntry)
	];
}

const isOn = (entry: Entry, day: string) => entry.firstDay <= day && day <= entry.lastDay;

/** Goals first, then what lasts the whole day, then by the clock. */
export function dayEntries(entries: readonly Entry[], day: string): Entry[] {
	const place = (entry: Entry) => {
		if (entry.hours) return entry.firstDay < day ? 0 : entry.hours.start;
		if (isGoal(entry)) return -3;
		return entry.kind === 'event' ? -2 : -1;
	};
	return entries.filter((entry) => isOn(entry, day)).sort((one, other) => place(one) - place(other));
}

/** The deadline of a goal or milestone, which is the black chip. */
export const isGoal = (entry: Entry): entry is DeadlineEntry =>
	entry.kind === 'deadline' && entry.item.type !== 'task';

export type Segment = {
	entry: Entry;
	/** Minutes after 03:00 of this day. */
	start: number;
	end: number;
	startsBefore: boolean;
	endsAfter: boolean;
};

/** The part of everything with hours that is on one day. */
export function hourSegments(entries: readonly Entry[], day: string): Segment[] {
	return dayEntries(entries, day).flatMap((entry) => {
		if (!entry.hours) return [];
		const shift = daysBetween(entry.firstDay, day) * DAY;
		const start = Math.max(0, entry.hours.start - shift);
		const end = Math.min(DAY, entry.hours.end - shift);
		return [
			{
				entry,
				start,
				end: Math.min(DAY, end - start <= 1 ? start + MIN_BLOCK : end),
				startsBefore: entry.hours.start < shift,
				endsAfter: entry.hours.end - shift > DAY
			}
		];
	});
}

/** An empty ID stands for things without an area. */
export const isShown = ({ areaId }: Entry, hidden: readonly string[]): boolean =>
	!hidden.includes(areaId ?? '');

export const isDone = (entry: Entry): boolean =>
	(entry.kind === 'task' && entry.item.status === 'done') ||
	(entry.kind === 'deadline' && entry.item.done);
