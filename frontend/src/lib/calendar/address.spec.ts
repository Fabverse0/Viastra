import { beforeEach, describe, expect, it, vi } from 'vitest';
import { calendarQuery, readAddress, readChoices, writeChoices } from './address';

const read = (query: string, fallback = {}) =>
	readAddress(new URLSearchParams(query), { view: 'week', date: '2026-12-26', ...fallback });

describe('the address', () => {
	it('names the view and the date', () => {
		expect(read('view=day&date=2027-01-02')).toEqual({ view: 'day', date: '2027-01-02' });
	});

	it('falls back for what is missing or wrong', () => {
		expect(read('')).toEqual({ view: 'week', date: '2026-12-26' });
		expect(read('view=year&date=2027-02-30')).toEqual({ view: 'week', date: '2026-12-26' });
		expect(read('date=1999-12-31')).toEqual({ view: 'week', date: '2026-12-26' });
	});

	it('can name an event to open', () => {
		expect(read('event=abc')).toEqual({ view: 'week', date: '2026-12-26', event: 'abc' });
	});

	it('is written the way it is read', () => {
		const address = { view: 'agenda', date: '2027-01-02', event: 'a b' } as const;
		expect(read(calendarQuery(address))).toEqual(address);
		expect(calendarQuery({ view: 'day', date: '2027-01-02' })).toBe('view=day&date=2027-01-02');
	});
});

describe('the choices of a device', () => {
	const store = new Map<string, string>();
	beforeEach(() => {
		store.clear();
		vi.stubGlobal('localStorage', {
			getItem: (key: string) => store.get(key) ?? null,
			setItem: (key: string, value: string) => void store.set(key, value)
		});
	});

	it('are kept for each person', () => {
		writeChoices('u1', { view: 'day', hidden: ['a1', ''] });
		expect(readChoices('u1')).toEqual({ view: 'day', hidden: ['a1', ''] });
		expect(readChoices('u2')).toEqual({ view: undefined, hidden: [] });
	});

	it.each(['no json', 'null', '{"view":"year","hidden":"a1"}', '{"hidden":[1]}'])(
		'start again after %s',
		(text) => {
			writeChoices('u1', { view: 'day', hidden: [] });
			for (const key of store.keys()) store.set(key, text);
			expect(readChoices('u1')).toEqual({ view: undefined, hidden: [] });
		}
	);

	it('do not need storage', () => {
		vi.stubGlobal('localStorage', undefined);
		writeChoices('u1', { view: 'day', hidden: [] });
		expect(readChoices('u1')).toEqual({ view: undefined, hidden: [] });
	});
});
