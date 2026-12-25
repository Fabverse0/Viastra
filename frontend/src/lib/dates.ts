import { getLocale } from '#lib/paraglide/runtime.js';

/** The backend accepts no later date. */
export const LAST_DAY = '2099-12-31';

type Locale = ReturnType<typeof getLocale>;

/** Dates of the API have no time zone, so they are only ever read and written as UTC. */
function parse(date: string): Date {
	return new Date(`${date}T00:00:00Z`);
}

export function addDays(date: string, days: number): string {
	const moved = parse(date);
	moved.setUTCDate(moved.getUTCDate() + days);
	return moved.toISOString().slice(0, 10);
}

/** Whether the text is an existing date written as YYYY-MM-DD. */
export function isDay(text: string): boolean {
	if (!/^\d{4}-\d{2}-\d{2}$/.test(text)) return false;
	const date = parse(text);
	return !Number.isNaN(date.valueOf()) && date.toISOString().startsWith(text);
}

/** For example "Senin, 4 Januari 2027". */
export function formatDay(date: string, locale: Locale = getLocale()): string {
	return format(date, locale, { weekday: 'long', month: 'long' });
}

/** For example "4 Jan 2027". */
export function formatShortDay(date: string, locale: Locale = getLocale()): string {
	return format(date, locale, { month: 'short' });
}

/** For example "4 Januari". */
export function formatDayOfYear(date: string, locale: Locale = getLocale()): string {
	return format(date, locale, { month: 'long', year: undefined });
}

/**
 * The day of a user, which starts at 03:00. Only a hint for when to ask the backend, which also
 * knows about days on which the clock changes.
 */
export function currentDay(timeZone: string, moment = new Date()): string {
	const shifted = new Date(moment.valueOf() - 3 * 60 * 60_000);
	const options = { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' } as const;
	const parts = new Intl.DateTimeFormat('en', options).formatToParts(shifted);
	const part = (wanted: string) => parts.find(({ type }) => type === wanted)?.value;
	return `${part('year')}-${part('month')}-${part('day')}`;
}

/** Monday is 0. */
export function weekdayOf(date: string): number {
	return (parse(date).getUTCDay() + 6) % 7;
}

function format(date: string, locale: Locale, options: Intl.DateTimeFormatOptions): string {
	return new Intl.DateTimeFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		day: 'numeric',
		year: 'numeric',
		timeZone: 'UTC',
		...options
	}).format(parse(date));
}

/** Monday is 0. */
export function weekdayName(index: number, locale: Locale = getLocale()): string {
	const options = { weekday: 'long', timeZone: 'UTC' } as const;
	// 4 January 2027 is a Monday.
	return new Intl.DateTimeFormat(locale, options).format(new Date(Date.UTC(2027, 0, 4 + index)));
}

/** For example "4 Jan 2027, 09.30", in the time zone of the device. */
export function formatMoment(moment: string, locale: Locale = getLocale()): string {
	return new Intl.DateTimeFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		day: 'numeric',
		month: 'short',
		year: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	}).format(new Date(moment));
}
