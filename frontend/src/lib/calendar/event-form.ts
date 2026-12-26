import type { CalendarEvent, CreateEventInput, PatchEventInput } from '#lib/api/calendar.js';
import { addDays, daysBetween } from '#lib/dates.js';
import { buildRule, nextDate, parseRule, type Repeat } from '#lib/tasks/recurrence.js';
import { DAY, clockAt, minutesInto } from './hours';

/** All of them are text, as the inputs have them. */
export type Times = { startDate: string; startTime: string; endDate: string; endTime: string };

export type EventForm = Times & {
	title: string;
	notes: string;
	/** Empty for no area. */
	areaId: string;
	allDay: boolean;
	/** Custom keeps a rule that the form cannot show. */
	schedule: 'once' | 'repeat' | 'custom';
	repeat: Repeat;
};

/** A place in the calendar, in minutes after 03:00 of the date. */
export type Span = { date: string; start: number; end: number };

export const timesOf = ({ date, start, end }: Span): Times => ({
	startDate: addDays(date, Math.floor(start / DAY)),
	startTime: clockAt(start),
	endDate: addDays(date, Math.floor(end / DAY)),
	endTime: clockAt(end)
});

export function emptyEventForm(span: Span): EventForm {
	return {
		title: '',
		notes: '',
		areaId: '',
		allDay: false,
		...timesOf(span),
		schedule: 'once',
		repeat: { frequency: 'WEEKLY', interval: 1, weekdays: [], until: '' }
	};
}

export function eventForm(event: CalendarEvent): EventForm {
	const { recurrenceRule } = event;
	const repeat = recurrenceRule === null ? undefined : parseRule(recurrenceRule);
	return {
		title: event.title,
		notes: event.notes,
		areaId: event.areaId ?? '',
		allDay: event.allDay,
		startDate: event.startDate,
		// Proposed when an event of whole days gets hours.
		startTime: event.startTime ?? '09:00',
		endDate: event.endDate,
		endTime: event.endTime ?? '10:00',
		schedule: repeat === undefined ? 'once' : repeat ? 'repeat' : 'custom',
		repeat: repeat ?? { frequency: 'WEEKLY', interval: 1, weekdays: [], until: '' }
	};
}

/** The backend wants an event to start on a date of its own rule. */
export function firstDate({ schedule, repeat, startDate }: EventForm): string {
	if (schedule !== 'repeat' || !startDate || !(repeat.interval >= 1)) return startDate;
	return nextDate(repeat, startDate, startDate) ?? startDate;
}

function timing(form: EventForm) {
	const startDate = firstDate(form);
	const endDate = addDays(form.endDate, daysBetween(form.startDate, startDate));
	if (form.allDay) return { allDay: true, startDate, endDate };
	return {
		allDay: false,
		startDate,
		startTime: form.startTime,
		endDate,
		endTime: form.endTime
	};
}

export function newEvent(form: EventForm): CreateEventInput {
	return {
		title: form.title.trim(),
		notes: form.notes,
		areaId: form.areaId || null,
		...timing(form),
		recurrenceRule: form.schedule === 'repeat' ? buildRule(form.repeat) : null
	};
}

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function eventChanges(event: CalendarEvent, form: EventForm): PatchEventInput {
	const changes: PatchEventInput = {};
	const title = form.title.trim();
	if (title !== event.title) changes.title = title;
	if (form.notes !== event.notes) changes.notes = form.notes;
	const areaId = form.areaId || null;
	if (areaId !== event.areaId) changes.areaId = areaId;
	const rule =
		form.schedule === 'custom'
			? event.recurrenceRule
			: form.schedule === 'repeat'
				? buildRule(form.repeat)
				: null;
	if (rule !== event.recurrenceRule) changes.recurrenceRule = rule;
	// An empty field cannot be sent. The form asks for it first.
	if (!form.startDate || !form.endDate) return { ...changes, startDate: form.startDate };
	const next = timing(form);
	if (form.allDay !== event.allDay) return { ...changes, ...next };
	const different = Object.entries(next).filter(
		([field, value]) => value !== event[field as keyof typeof next]
	);
	return { ...changes, ...Object.fromEntries(different) };
}

const minuteOf = (date: string, time: string, from: string) =>
	daysBetween(from, date) * DAY + minutesInto(time);

/** Another start keeps the length. An input that is being typed in is empty for a moment. */
export function withStart(times: Times, startDate: string, startTime: string): Times {
	const { endDate, endTime } = times;
	const known = [times.startDate, times.startTime, endDate, endTime, startDate, startTime];
	if (known.some((part) => part === '')) return { startDate, startTime, endDate, endTime };
	const length =
		minuteOf(endDate, endTime, times.startDate) -
		minuteOf(times.startDate, times.startTime, times.startDate);
	const start = minutesInto(startTime);
	return timesOf({ date: startDate, start, end: Math.max(start, start + length) });
}

export function endsTooEarly(
	form: Times & { allDay: boolean },
	changes?: PatchEventInput
): boolean {
	if (
		changes &&
		!['allDay', 'startDate', 'startTime', 'endDate', 'endTime'].some((field) => field in changes)
	) {
		return false;
	}
	const { startDate, startTime, endDate, endTime, allDay } = form;
	if (!startDate || !endDate) return false;
	if (allDay) return endDate < startDate;
	if (!startTime || !endTime) return false;
	return minuteOf(endDate, endTime, startDate) <= minutesInto(startTime);
}

/** An hour that is likely to be right. The minute is that of now, after 03:00. */
export function defaultSpan(date: string, today: string, minute: number): Span {
	const start = date === today ? Math.min(DAY - 60, Math.ceil((minute + 1) / 60) * 60) : 6 * 60;
	return { date, start, end: start + 60 };
}

/** Where one occurrence of a repeating event is now. */
export function occurrenceTimes(event: CalendarEvent, date: string): Times {
	const { move } = event.changes.find(({ occurrenceDate }) => occurrenceDate === date) ?? {};
	const days = daysBetween(event.startDate, event.endDate);
	const at = move ?? { ...event, startDate: date, endDate: addDays(date, days) };
	return {
		startDate: at.startDate,
		startTime: at.startTime ?? '',
		endDate: at.endDate,
		endTime: at.endTime ?? ''
	};
}

/** The day to show for a link to an event: its next one, or else its first. */
export function shownDate(
	{ recurrenceRule, startDate, changes }: CalendarEvent,
	today: string
): string {
	if (recurrenceRule === null) return startDate;
	const repeat = parseRule(recurrenceRule);
	const replaced = new Set(changes.map(({ occurrenceDate }) => occurrenceDate));
	const moved = changes
		.flatMap(({ cancelled, move }) => (!cancelled && move ? [move.startDate] : []))
		.sort();
	// The start is only a fallback while that date was not called off or moved away.
	const own = changes.find(({ occurrenceDate }) => occurrenceDate === startDate);
	const fallback =
		own?.move && !own.cancelled
			? own.move.startDate
			: own?.cancelled
				? (moved.find((date) => date >= today) ?? moved[0] ?? today)
				: startDate;
	// The dates of a rule that the form cannot show are not known here.
	if (!repeat) return fallback;

	const firstOnOrAfter = (from: string) => {
		if (repeat.until && from > repeat.until) return moved.find((date) => date >= from);
		let date = nextDate(repeat, startDate, from);
		while (date && (!repeat.until || date <= repeat.until) && replaced.has(date)) {
			date = nextDate(repeat, startDate, addDays(date, 1));
		}
		const earliestMove = moved.find((date) => date >= from);
		if (!date || (repeat.until && date > repeat.until)) return earliestMove;
		return earliestMove && earliestMove < date ? earliestMove : date;
	};

	const first = moved[0] && moved[0] < startDate ? moved[0] : startDate;
	return firstOnOrAfter(today) ?? firstOnOrAfter(first) ?? fallback;
}
