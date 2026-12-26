import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { DayItem } from './day';
import { Places, Settling, withHeld } from './settling.svelte';

const item = { task: { id: 'a' }, occurrenceDate: null, status: 'open' } as DayItem;
const [from, to] = [{ left: 0, top: 10 } as DOMRect, { left: 0, top: 60 } as DOMRect];
const duration = (settling: Settling) =>
	settling.slide(undefined as unknown as Element, { from, to }).duration;

beforeEach(() => vi.useFakeTimers({ toFake: ['performance'] }));
afterEach(() => vi.useRealTimers());

it('moves rows only right after one was let go', () => {
	const settling = new Settling();
	expect(duration(settling)).toBe(0);
	settling.hold(item);
	expect(settling.has('a')).toBe(true);
	settling.letGo('a');
	expect(settling.has('a')).toBe(false);
	expect(duration(settling)).toBe(260);
	vi.advanceTimersByTime(200);
	expect(duration(settling)).toBe(0);
});

it('does not move anything when the tick is taken back', () => {
	const settling = new Settling();
	settling.hold(item);
	settling.drop('a');
	settling.letGo('a');
	expect(duration(settling)).toBe(0);
});

it('keeps a ticked task that the server no longer lists, once', () => {
	const ids = (listed: string[], belongs = true) =>
		withHeld(
			listed.map((id) => ({ id })),
			[item],
			() => belongs
		).map(({ id }) => id);
	expect(ids(['b'])).toEqual(['b', 'a']);
	expect(ids(['a', 'b'])).toEqual(['a', 'b']);
	expect(ids(['b'], false)).toEqual(['b']);
});

it('holds occurrences independently and only adds the parent task once', () => {
	const settling = new Settling();
	const first = { ...item, occurrenceDate: '2027-01-01' };
	const second = { ...item, occurrenceDate: '2027-01-02' };
	settling.hold(first);
	settling.hold(second);
	expect(withHeld([], settling.items, () => true)).toEqual([item.task]);
	settling.drop('a/2027-01-01');
	expect(settling.items).toEqual([second]);
});

it('keeps a ticked task in its place, although the server lists it last or not at all', () => {
	const places = new Places();
	const show = (ids: string[], held: string[] = []) =>
		places
			.keep(
				ids.map((id) => ({ id })),
				({ id }) => id,
				(id) => held.includes(id)
			)
			.map(({ id }) => id)
			.join();
	expect(show(['a', 'b', 'c'])).toBe('a,b,c');
	expect(show(['b', 'c', 'a'], ['a'])).toBe('a,b,c');
	expect(show(['c', 'b', 'a'], ['a', 'b'])).toBe('a,b,c');
	expect(show(['c', 'b', 'a'])).toBe('c,b,a');
	expect(show(['c', 'new'], ['new'])).toBe('c,new');
});

it('keeps the row of a task in its place while one of its occurrences is held', () => {
	const settling = new Settling();
	const places = new Places();
	const keep = (ids: string[]) => places.keep(ids, (id) => id, settling.holdsTask);
	keep(['a', 'b']);
	settling.hold({ ...item, occurrenceDate: '2027-01-01' });
	expect(keep(['b', 'a'])).toEqual(['a', 'b']);
});
