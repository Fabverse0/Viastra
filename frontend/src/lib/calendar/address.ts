import { personalKey } from '#lib/data/personal.js';
import { LAST_DAY, isDay } from '#lib/dates.js';
import { views, type View } from './range';

export type Address = { view: View; date: string; event?: string };

/** What a device remembers. */
export type Choices = {
	/** The view that was open last. */
	view: View | undefined;
	/** Areas that are not shown. An empty ID stands for things without an area. */
	hidden: string[];
};

const viewOf = (value: unknown) => views.find((name) => name === value);

export function readAddress(
	params: Pick<URLSearchParams, 'get'>,
	fallback: { view: View; date: string }
): Address {
	const date = params.get('date') ?? '';
	const event = params.get('event');
	return {
		view: viewOf(params.get('view')) ?? fallback.view,
		date: isDay(date) && date >= '2000-01-01' && date <= LAST_DAY ? date : fallback.date,
		...(event ? { event } : {})
	};
}

export function calendarQuery({ view, date, event }: Address): string {
	return new URLSearchParams({ view, date, ...(event ? { event } : {}) }).toString();
}

export function readChoices(userId: string): Choices {
	try {
		const kept: unknown = JSON.parse(localStorage.getItem(personalKey(userId, 'calendar')) ?? '');
		const { view, hidden } = kept as Partial<Record<keyof Choices, unknown>>;
		const isList = Array.isArray(hidden) && hidden.every((id) => typeof id === 'string');
		return { view: viewOf(view), hidden: isList ? (hidden as string[]) : [] };
	} catch {
		return { view: undefined, hidden: [] };
	}
}

export function writeChoices(userId: string, choices: Choices): void {
	try {
		localStorage.setItem(personalKey(userId, 'calendar'), JSON.stringify(choices));
	} catch {
		// Without storage the calendar opens the way it does the first time.
	}
}
