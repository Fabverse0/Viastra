import type { Calendar } from '#lib/api/calendar.js';
import { LAST_DAY, addDays } from '#lib/dates.js';

type Range = { from: string; to: string };

const STEP = 28;
/** The backend gives no more days at once. */
const MOST = 62;

/** The days of the agenda after loading earlier and later ones a number of times. */
export function agendaRange(date: string, earlier: number, later: number): Range {
	const from = addDays(date, -STEP * earlier);
	const to = addDays(date, STEP * later - 1);
	return { from: from < '2000-01-01' ? '2000-01-01' : from, to: to > LAST_DAY ? LAST_DAY : to };
}

export function windows({ from, to }: Range): Range[] {
	const result: Range[] = [];
	for (let start = from; start <= to; start = addDays(start, MOST)) {
		const end = addDays(start, MOST - 1);
		result.push({ from: start, to: end < to ? end : to });
	}
	return result;
}

/** Something that runs over the end of one answer is in the next as well. */
export function joinCalendars(parts: Calendar[]): Calendar {
	const once = <Item>(items: Item[], keyOf: (item: Item) => string) => [
		...new Map(items.map((item) => [keyOf(item), item])).values()
	];
	const occurrence = ({ id, occurrenceDate }: { id: string; occurrenceDate: string | null }) =>
		`${id} ${occurrenceDate ?? ''}`;
	return {
		from: parts[0].from,
		to: parts[parts.length - 1].to,
		events: once(
			parts.flatMap(({ events }) => events),
			occurrence
		),
		tasks: once(
			parts.flatMap(({ tasks }) => tasks),
			occurrence
		),
		deadlines: once(
			parts.flatMap(({ deadlines }) => deadlines),
			({ type, id }) => `${type} ${id}`
		)
	};
}
