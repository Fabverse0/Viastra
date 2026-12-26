import { expect, it } from 'vitest';
import { agendaRange, joinCalendars, windows } from './agenda';
import type { Calendar } from '#lib/api/calendar.js';

it('starts with four weeks from the chosen day, and grows both ways', () => {
	expect(agendaRange('2026-12-26', 0, 1)).toEqual({ from: '2026-12-26', to: '2027-01-22' });
	expect(agendaRange('2026-12-26', 1, 2)).toEqual({ from: '2026-11-28', to: '2027-02-19' });
	expect(agendaRange('2000-01-10', 1, 1).from).toBe('2000-01-01');
	expect(agendaRange('2099-12-20', 0, 1).to).toBe('2099-12-31');
});

it('asks for no more days at once than the backend gives', () => {
	expect(windows({ from: '2026-12-01', to: '2026-12-31' })).toEqual([
		{ from: '2026-12-01', to: '2026-12-31' }
	]);
	expect(windows({ from: '2026-01-01', to: '2026-05-01' })).toEqual([
		{ from: '2026-01-01', to: '2026-03-03' },
		{ from: '2026-03-04', to: '2026-05-01' }
	]);
});

it('has something that is in two answers once', () => {
	const part = (from: string, to: string, events: string[]) =>
		({
			from,
			to,
			events: events.map((id) => ({ id, occurrenceDate: null })),
			tasks: [{ id: 't', occurrenceDate: from }],
			deadlines: []
		}) as unknown as Calendar;
	const joined = joinCalendars([part('a', 'b', ['1', '2']), part('c', 'd', ['2', '3'])]);
	expect([joined.from, joined.to]).toEqual(['a', 'd']);
	expect(joined.events.map(({ id }) => id)).toEqual(['1', '2', '3']);
	expect(joined.tasks).toHaveLength(2);
});
