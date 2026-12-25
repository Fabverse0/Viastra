import { it, expect } from 'vitest';
import type { TimelineItem } from '#lib/api/timeline.js';
import { groupEvents, clock } from './events';

const event: TimelineItem = {
	id: '1',
	type: 'task.completed',
	source: 'app',
	entityId: 'a',
	entityType: 'task',
	entityDate: null,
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
