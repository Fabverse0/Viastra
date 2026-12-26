import type { Calendar, CalendarEventItem, CalendarTask } from '#lib/api/calendar.js';
import { addDays, formatNearDay } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { clockText } from '#lib/tasks/day.js';

/** One line of today's schedule. */
export type AgendaEntry = {
	key: string;
	type: 'event' | 'task';
	id: string;
	title: string;
	areaId: string | null;
	/** An hour, or a word when it takes the whole day or began earlier. */
	start: string;
	/** Until when, and from which day an event was moved. The list of tasks says that of a task. */
	details: string[];
	done: boolean;
	startsAt: string | null;
	endsAt: string | null;
};

/** The events of a day and the tasks that have hours on it, in the order of the day. */
export function agendaOf({ events, tasks }: Calendar, date: string): AgendaEntry[] {
	const planned = tasks.filter(
		({ startTime, status }) => startTime !== null && status !== 'skipped'
	);
	const moment = ({ startsAt }: AgendaEntry) =>
		startsAt === null ? -Infinity : Date.parse(startsAt);
	return [
		...events.map((event) => entryOf('event', event, event.startDate, untilOf(event, date), date)),
		...planned.map((task) =>
			entryOf(
				'task',
				task,
				task.date,
				m.today_calendar_until({ end: clockText(task.endTime) }),
				date
			)
		)
	].sort((one, other) => {
		const [first, second] = [moment(one), moment(other)];
		return first === second ? 0 : first - second;
	});
}

function entryOf(
	type: AgendaEntry['type'],
	item: CalendarEventItem | CalendarTask,
	from: string,
	until: string,
	date: string
): AgendaEntry {
	const { id, title, areaId, startTime, startsAt, endsAt, occurrenceDate, moved } = item;
	let start = clockText(startTime);
	if (startTime === null) start = m.today_calendar_all_day();
	else if (from < date) start = m.today_calendar_continued();
	const origin =
		type === 'event' && moved && occurrenceDate !== null && occurrenceDate !== from
			? m.today_calendar_moved({ date: formatNearDay(occurrenceDate, date) })
			: '';
	return {
		key: `${type}-${id}-${occurrenceDate ?? ''}`,
		type,
		id,
		title,
		areaId,
		start,
		details: [until, origin].filter(Boolean),
		done: 'status' in item && item.status === 'done',
		startsAt,
		endsAt
	};
}

function untilOf({ allDay, endDate, endTime }: CalendarEventItem, date: string): string {
	// The last moment of this day is written as the first of the next one.
	const today = endDate <= date || (endDate === addDays(date, 1) && endTime === '03:00');
	if (today) return allDay ? '' : m.today_calendar_until({ end: clockText(endTime) });
	const day = formatNearDay(endDate, date);
	return m.today_calendar_until({ end: allDay ? day : `${day} ${clockText(endTime)}` });
}

/** What to show when there is room for a few: what is over goes first, the oldest of it before the rest. */
export function fitting(entries: AgendaEntry[], limit: number, now: Date): AgendaEntry[] {
	let spare = entries.length - limit;
	const isOver = ({ endsAt }: AgendaEntry) =>
		endsAt !== null && Date.parse(endsAt) <= now.valueOf();
	return entries.filter((entry) => !(spare > 0 && isOver(entry) && spare--)).slice(0, limit);
}
