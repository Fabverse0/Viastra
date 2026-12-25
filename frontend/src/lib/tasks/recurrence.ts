import { LAST_DAY, addDays, weekdayOf } from '#lib/dates.js';

export const frequencies = ['DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'] as const;
export const weekdays = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'] as const;

export type Frequency = (typeof frequencies)[number];
export type Weekday = (typeof weekdays)[number];

/** The part of RRULE that the form offers. Days of the month and year follow from the start. */
export type Repeat = {
	frequency: Frequency;
	interval: number;
	/** Only used for WEEKLY. Empty means the weekday of the start. */
	weekdays: Weekday[];
	/** The last possible day, or an empty string. */
	until: string;
};

export function buildRule({ frequency, interval, weekdays: chosen, until }: Repeat): string {
	const parts = [`FREQ=${frequency}`];
	if (interval > 1) parts.push(`INTERVAL=${interval}`);
	if (frequency === 'WEEKLY' && chosen.length > 0) {
		parts.push(`BYDAY=${weekdays.filter((day) => chosen.includes(day)).join(',')}`);
	}
	if (until) parts.push(`UNTIL=${until.replaceAll('-', '')}`);
	return parts.join(';');
}

/** Returns null for a rule that the form cannot show without losing a part of it. */
export function parseRule(rule: string): Repeat | null {
	const parts = new Map(
		rule.split(';').map((part) => {
			const [name, value = ''] = part.split('=');
			return [name, value];
		})
	);
	const frequency = frequencies.find((name) => name === parts.get('FREQ'));
	if (!frequency) return null;
	const repeat: Repeat = { frequency, interval: 1, weekdays: [], until: '' };
	for (const [name, value] of parts) {
		if (name === 'FREQ') continue;
		if (name === 'INTERVAL' && /^[1-9]\d*$/.test(value)) {
			repeat.interval = Number(value);
		} else if (name === 'UNTIL' && /^\d{8}$/.test(value)) {
			repeat.until = `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6)}`;
		} else if (name === 'BYDAY' && frequency === 'WEEKLY') {
			const days = value.split(',');
			repeat.weekdays = weekdays.filter((day) => days.includes(day));
			if (repeat.weekdays.length !== days.length) return null;
		} else {
			return null;
		}
	}
	return repeat;
}

/**
 * The first date from `from` on that belongs to the rule, counted from the start as the backend
 * does. Ignores the last day. Returns undefined when that date is too far away to be stored.
 */
export function nextDate(repeat: Repeat, start: string, from: string): string | undefined {
	for (let date = from > start ? from : start; date <= LAST_DAY; date = addDays(date, 1)) {
		if (fits(repeat, start, date)) return date;
	}
	return undefined;
}

function fits({ frequency, interval, weekdays: chosen }: Repeat, start: string, date: string) {
	const [first, day] = [read(start), read(date)];
	switch (frequency) {
		case 'DAILY':
			return (day.number - first.number) % interval === 0;
		case 'WEEKLY': {
			const weeks = Math.floor((day.number - first.number + first.weekday) / 7);
			const wanted = chosen.length > 0 ? chosen : [weekdays[first.weekday]];
			return weeks % interval === 0 && wanted.includes(weekdays[day.weekday]);
		}
		case 'MONTHLY': {
			const months = (day.year - first.year) * 12 + day.month - first.month;
			return months % interval === 0 && day.day === first.day;
		}
		case 'YEARLY':
			return (
				(day.year - first.year) % interval === 0 &&
				day.month === first.month &&
				day.day === first.day
			);
	}
}

function read(text: string) {
	const [year, month, day] = text.split('-').map(Number);
	const number = Date.UTC(year, month - 1, day) / 86_400_000;
	return { year, month, day, number, weekday: weekdayOf(text) };
}
