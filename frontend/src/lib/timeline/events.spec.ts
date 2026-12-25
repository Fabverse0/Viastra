import { it, expect } from 'vitest';
import type { TimelineItem } from '#lib/api/timeline.js';
import { groupEvents, clock, withTimes } from './events';

const event: TimelineItem = {
	id: '1',
	type: 'task.completed',
	source: 'app',
	entityId: 'a',
	entityType: 'task',
	entityDate: null,
	goalId: null,
	occurredAt: '2026-12-25T19:59:59Z',
	day: '2026-12-25'
};

it('keeps the API day and write order even at 02.59, with ties and overlapping pages', () => {
	const other = { ...event, id: '2' };
	const next = { ...event, id: '3', day: '2026-12-26', occurredAt: '2026-12-25T20:00:00Z' };
	expect(clock(event.occurredAt, 'Asia/Jakarta')).toBe('02.59');
	expect(groupEvents([next, event, other, event])).toEqual([
		{ day: next.day, events: [next] },
		{ day: event.day, events: [event, other] }
	]);
});

it('marks a time that repeats within the same minute', () => {
	const at = (id: string, occurredAt: string) => ({ ...event, id, occurredAt });
	const rows = withTimes(
		[
			at('1', '2026-12-25T10:00:59Z'),
			at('2', '2026-12-25T10:00:01Z'),
			at('3', '2026-12-25T09:59:59Z')
		],
		'Asia/Jakarta'
	);
	expect(rows.map(({ time, repeated }) => [time, repeated])).toEqual([
		['17.00', false],
		['17.00', true],
		['16.59', false]
	]);
});
