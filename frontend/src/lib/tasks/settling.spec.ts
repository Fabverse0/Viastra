import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { DayItem } from './day';
import { Settling, withHeld } from './settling.svelte';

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
