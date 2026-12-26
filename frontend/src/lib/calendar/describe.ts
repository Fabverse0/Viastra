import { addDays, formatNearDay, formatWeekday } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { isDone, type Entry } from './entries';
import { DAY, clockAt, showTime } from './hours';

/** For example "08.00 sampai 09.40". Undefined for what has no hours. */
export function hoursText({ hours }: Entry): string | undefined {
	return hours
		? m.calendar_range({ from: shownAt(hours.start), to: shownAt(hours.end) })
		: undefined;
}

const shownAt = (minutes: number) => showTime(clockAt(minutes));

/** For example "Senin, 28 Desember, 08.00". */
export function whenText(
	{ date, start }: { date: string; start?: number | null },
	today: string
): string {
	if (start === undefined || start === null) return formatNearDay(date, today);
	return `${formatNearDay(addDays(date, Math.floor(start / DAY)), today)}, ${shownAt(start)}`;
}

/** What the row of a day says about an entry, next to its title. */
export function describeEntry(entry: Entry, day: string): string[] {
	const { hours, firstDay, lastDay, kind, item } = entry;
	const words: string[] = [];
	if (hours && firstDay !== lastDay) {
		words.push(
			m.calendar_since_day({ date: whenText({ date: firstDay, start: hours.start }, day) }),
			m.calendar_until_day({ date: whenText({ date: firstDay, start: hours.end }, day) })
		);
	} else if (hours) {
		words.push(hoursText(entry) ?? '');
	} else if (kind === 'event') {
		words.push(m.calendar_all_day());
		if (day < lastDay) words.push(m.calendar_until_day({ date: formatNearDay(lastDay, day) }));
	}
	if (kind === 'deadline') {
		words.push(
			{ goal: m.calendar_goal_ends, milestone: m.calendar_milestone_ends, task: m.calendar_task_due }[
				item.type
			]()
		);
		return words;
	}
	if (kind === 'task') {
		if (item.status === 'skipped') words.push(m.occurrence_skipped());
		if (entry.dueToday) words.push(m.calendar_due_today());
	}
	const { occurrenceDate } = item;
	if (occurrenceDate !== null && occurrenceDate !== firstDay) {
		words.push(m.calendar_moved_from({ date: formatNearDay(occurrenceDate, day) }));
	}
	return words;
}

const kindOf = (entry: Entry): string => {
	if (entry.kind === 'event') return m.calendar_kind_event();
	if (entry.kind === 'task') return m.calendar_kind_task();
	return {
		goal: m.calendar_kind_goal,
		milestone: m.calendar_kind_milestone,
		task: m.calendar_kind_due
	}[entry.item.type]();
};

/** Everything that a small block shows with its place, size and colour. */
export function entryLabel(
	entry: Entry,
	day: string,
	area?: string,
	done = isDone(entry)
): string {
	return [
		entry.title,
		kindOf(entry),
		formatNearDay(day, day),
		hoursText(entry),
		entry.kind === 'task' && entry.item.status === 'skipped' && m.occurrence_skipped(),
		area,
		done && m.calendar_done()
	]
		.filter(Boolean)
		.join(', ');
}

export const countText = (count: number): string =>
	count === 1 ? m.calendar_day_count_one() : m.calendar_day_count({ count });

/** For example "Hari ini", "Besok" or "Senin, 28 Desember". */
export function dayTitle(date: string, today: string): string {
	if (date === today) return m.calendar_today();
	if (date === addDays(today, 1)) return m.calendar_tomorrow();
	return formatNearDay(date, today);
}

/** Explains a time after midnight, which is still part of the day before. */
export function nightText(date: string, time: string): string | undefined {
	if (!date || !time || time >= '03:00') return undefined;
	return m.calendar_night({
		time: showTime(time),
		day: formatWeekday(date),
		next: formatWeekday(addDays(date, 1))
	});
}
