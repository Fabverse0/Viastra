import type { ReviewKind } from '#lib/api/reviews.js';
import { addDays, formatDate, formatDayOfYear } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';
import { monthOf, shiftMonth, weekOf, type Range } from '#lib/timeline/period.js';

export const reviewKinds: ReviewKind[] = ['weekly', 'monthly', 'yearly'];

/** The backend knows no earlier year. */
export const FIRST_DAY = '0001-01-01';

type Locale = ReturnType<typeof getLocale>;

export function isReviewKind(text: string): text is ReviewKind {
	return (reviewKinds as string[]).includes(text);
}

export function readKind(params: Pick<URLSearchParams, 'get'>): ReviewKind {
	const kind = params.get('kind') ?? '';
	return isReviewKind(kind) ? kind : 'weekly';
}

/** The period that holds a date. Both ends belong to it. */
export function periodAt(kind: ReviewKind, date: string): Range {
	if (kind === 'weekly') return weekOf(date);
	if (kind === 'monthly') return monthOf(date.slice(0, 7));
	return { from: `${date.slice(0, 4)}-01-01`, to: `${date.slice(0, 4)}-12-31` };
}

export function stepPeriod(kind: ReviewKind, date: string, by: number): Range {
	const { from } = periodAt(kind, date);
	if (kind === 'weekly') return periodAt(kind, addDays(from, by * 7));
	return periodAt(kind, `${shiftMonth(from.slice(0, 7), kind === 'monthly' ? by : by * 12)}-01`);
}

export type Nearness = 'future' | 'current' | 'previous' | 'past';

export function nearness(kind: ReviewKind, date: string, today: string): Nearness {
	const { from } = periodAt(kind, date);
	const current = periodAt(kind, today).from;
	if (from === current) return 'current';
	if (from > current) return 'future';
	return from === stepPeriod(kind, today, -1).from ? 'previous' : 'past';
}

/** For example "21 sampai 27 Desember", "Desember 2026" or "2026". */
export function periodTitle(
	kind: ReviewKind,
	date: string,
	today: string,
	locale: Locale = getLocale()
): string {
	if (kind === 'yearly') return date.slice(0, 4);
	if (kind === 'monthly') return monthName(date, locale, true);
	const { from, to } = weekOf(date);
	const year = to.slice(0, 4);
	const crossesYear = from.slice(0, 4) !== year;
	const end =
		crossesYear || year !== today.slice(0, 4)
			? formatDate(to, locale)
			: formatDayOfYear(to, locale);
	let start = formatDayOfYear(from, locale);
	if (crossesYear) start = formatDate(from, locale);
	else if (from.slice(0, 7) === to.slice(0, 7)) start = String(Number(from.slice(8)));
	return m.review_range({ from: start, to: end }, { locale });
}

/** For example "Desember", or "Desember 2026" with the year. */
export function monthName(date: string, locale: Locale = getLocale(), withYear = false): string {
	return new Intl.DateTimeFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		month: 'long',
		year: withYear ? 'numeric' : undefined,
		timeZone: 'UTC'
	}).format(new Date(`${date.slice(0, 7)}-01T00:00:00Z`));
}
