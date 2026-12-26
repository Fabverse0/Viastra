import {
	LAST_DAY,
	addDays,
	daysBetween,
	formatDate,
	formatDayOfYear,
	formatNearDay,
	weekdayOf
} from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';

export const views = ['month', 'week', 'day', 'agenda'] as const;
export type View = (typeof views)[number];

const FIRST_DAY = '2000-01-01';

type Locale = ReturnType<typeof getLocale>;

const daysFrom = (first: string, count: number) =>
	Array.from({ length: count }, (_, index) => addDays(first, index));
const mondayOf = (date: string) => addDays(date, -weekdayOf(date));
export const monthOf = (date: string) => date.slice(0, 7);

export const weekDays = (date: string): string[] => daysFrom(mondayOf(date), 7);

/** Always six weeks, so that the grid keeps its height and holds every week of the month. */
export const monthDays = (date: string): string[] =>
	daysFrom(mondayOf(`${monthOf(date)}-01`), 42);

export function viewDays(view: Exclude<View, 'agenda'>, date: string): string[] {
	if (view === 'day') return [date];
	return view === 'week' ? weekDays(date) : monthDays(date);
}

/** Where the arrows go: a day, a week or a month further. */
export function step(view: View, date: string, by: 1 | -1): string {
	const next = view === 'month' ? stepMonth(date, by) : addDays(date, view === 'day' ? by : 7 * by);
	if (next < FIRST_DAY) return FIRST_DAY;
	return next > LAST_DAY ? LAST_DAY : next;
}

export function stepMonth(date: string, by: 1 | -1): string {
	const [year, month, day] = date.split('-').map(Number);
	const lastOfNext = new Date(Date.UTC(year, month + by, 0));
	lastOfNext.setUTCDate(Math.min(day, lastOfNext.getUTCDate()));
	return lastOfNext.toISOString().slice(0, 10);
}

/** Names what is on screen, and the year only when it could be misunderstood. */
export function viewTitle(
	view: View,
	date: string,
	today: string,
	locale: Locale = getLocale()
): string {
	if (view === 'month') return monthTitle(date, locale);
	if (view === 'day') return formatNearDay(date, today, locale);
	const far = Math.abs(daysBetween(today, date)) > 300;
	const name = (day: string) => (far ? formatDate(day, locale) : formatDayOfYear(day, locale));
	if (view === 'agenda') return m.calendar_from_day({ date: name(date) }, { locale });
	const week = weekDays(date);
	const sameMonth = monthOf(week[0]) === monthOf(week[6]);
	const from = sameMonth ? String(Number(week[0].slice(8))) : name(week[0]);
	return m.calendar_range({ from, to: name(week[6]) }, { locale });
}

/** For example "Desember 2026". */
export function monthTitle(date: string, locale: Locale = getLocale()): string {
	return new Intl.DateTimeFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		month: 'long',
		year: 'numeric',
		timeZone: 'UTC'
	}).format(new Date(`${date}T00:00:00Z`));
}
