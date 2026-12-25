import type { FocusDay } from '#lib/api/tasks.js';
import { addDays, isDay, weekdayOf } from '#lib/dates.js';

export type Period = 'week' | 'month' | 'all' | 'custom';
/** An empty end is open. */
export type Range = { from: string; to: string };

/** The whole week, from Monday. */
export function weekOf(day: string): Range {
	const from = addDays(day, -weekdayOf(day));
	return { from, to: addDays(from, 6) };
}

export function shiftMonth(month: string, by: number): string {
	const moved = new Date(`${month}-01T00:00:00Z`);
	moved.setUTCMonth(moved.getUTCMonth() + by);
	return moved.toISOString().slice(0, 7);
}

/** The month as YYYY-MM. */
export function monthOf(month: string): Range {
	return { from: `${month}-01`, to: addDays(`${shiftMonth(month, 1)}-01`, -1) };
}

export function readRange(params: Pick<URLSearchParams, 'get'>): Range {
	const read = (name: string) => {
		const day = params.get(name) ?? '';
		return isDay(day) ? day : '';
	};
	return { from: read('from'), to: read('to') };
}

export function rangeSearch({ from, to }: Range): string {
	const params = new URLSearchParams();
	if (from) params.set('from', from);
	if (to) params.set('to', to);
	return params.size ? `?${params}` : '';
}

// A week and a month are never as long as each other, so the two cannot be mistaken.
export function periodOf(range: Range, today: string): Period {
	if (!range.from && !range.to) return 'all';
	const is = (other: Range) => range.from === other.from && range.to === other.to;
	if (is(weekOf(today))) return 'week';
	if (is(monthOf(today.slice(0, 7)))) return 'month';
	return 'custom';
}

/** The days on which every focus was done. */
export function stampDays(days: FocusDay[]): string[] {
	return days.filter(({ total, done }) => total > 0 && done === total).map(({ date }) => date);
}
