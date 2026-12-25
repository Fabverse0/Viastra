import { beforeEach, expect, it, vi } from 'vitest';
import type { DayItem } from './day';
import { completion } from './completion';

const api = vi.hoisted(() => ({ patchTask: vi.fn(), setOccurrenceStatus: vi.fn() }));
vi.mock('#lib/api/tasks.js', () => api);
const item = (fields: Partial<DayItem>) =>
	({ task: { id: 'a' }, occurrenceDate: null, status: 'open', ...fields }) as DayItem;

beforeEach(() => {
	api.patchTask.mockReset();
	api.setOccurrenceStatus.mockReset();
});

it('completes a task, and takes it back', () => {
	const { save, undo } = completion(item({}));
	void save(true);
	void undo();
	expect(api.patchTask.mock.calls).toEqual([
		['a', { completed: true }],
		['a', { completed: false }]
	]);
});

it.each(['open', 'skipped'] as const)(
	'gives an occurrence that was %s that state back',
	(status) => {
		const { save, undo } = completion(item({ occurrenceDate: '2027-01-04', status }));
		void save(true);
		void undo();
		expect(api.setOccurrenceStatus.mock.calls).toEqual([
			['a', '2027-01-04', 'done'],
			['a', '2027-01-04', status]
		]);
	}
);
