import { describe, expect, it } from 'vitest';
import type { OccurrenceStatus, Task, TaskDay, TaskOccurrence } from '#lib/api/tasks.js';
import { planDay } from './day';

const date = '2027-01-04';

function task(id: string, fields: Partial<Task> = {}): Task {
	return {
		id,
		title: id,
		notes: '',
		areaId: null,
		milestoneId: null,
		dueDate: null,
		recurrenceRule: null,
		recurrenceStart: null,
		completedAt: null,
		createdAt: '',
		updatedAt: '',
		archivedAt: null,
		...fields
	};
}

const recurring = (id: string) => task(id, { recurrenceRule: 'FREQ=DAILY', recurrenceStart: date });
const occurrence = (of: Task, status: OccurrenceStatus): TaskOccurrence => ({
	task: of,
	date,
	status,
	completedAt: status === 'done' ? `${date}T03:00:00Z` : null
});

function plan(day: Partial<TaskDay>) {
	const result = planDay({
		date,
		focus: [],
		dueTasks: [],
		occurrences: [],
		completedTasks: [],
		overdueTasks: [],
		...day
	});
	const ids = (items: (typeof result)['open']) => items.map((item) => item.task.id);
	return {
		result,
		focus: ids(result.focus),
		overdue: ids(result.overdue),
		open: ids(result.open),
		closed: ids(result.closed)
	};
}

describe('planDay', () => {
	it('shows a focus task only as focus', () => {
		const chosen = task('chosen', { dueDate: date });
		const late = task('late', { dueDate: '2027-01-01' });
		const { focus, open, overdue } = plan({
			focus: [late, chosen],
			dueTasks: [chosen, task('other', { dueDate: date })],
			overdueTasks: [late]
		});
		expect({ focus, open, overdue }).toEqual({
			focus: ['late', 'chosen'],
			open: ['other'],
			overdue: []
		});
	});

	it('keeps a completed focus task in its place', () => {
		const done = task('done', { completedAt: `${date}T03:00:00Z` });
		const { result, closed } = plan({ focus: [done, task('next')], completedTasks: [done] });
		expect(result.focus.map((item) => item.status)).toEqual(['done', 'open']);
		expect(closed).toEqual([]);
	});

	it('takes the status of a recurring focus task from its occurrence', () => {
		const run = recurring('run');
		const { result } = plan({ focus: [run], occurrences: [occurrence(run, 'done')] });
		expect(result.focus).toEqual([{ task: run, occurrenceDate: date, status: 'done' }]);
	});

	it('leaves out the status buttons of a recurring focus task that no longer falls on the day', () => {
		const { result } = plan({ focus: [recurring('moved')] });
		expect(result.focus[0]).toMatchObject({ occurrenceDate: null, status: 'open' });
		expect(result.focus[0].task.recurrenceRule).not.toBeNull();
	});

	it('separates occurrences by status', () => {
		const { open, closed } = plan({
			occurrences: [
				occurrence(recurring('a'), 'open'),
				occurrence(recurring('b'), 'done'),
				occurrence(recurring('c'), 'skipped')
			]
		});
		expect({ open, closed }).toEqual({ open: ['a'], closed: ['b', 'c'] });
	});

	it('lists a task that was due and completed today once', () => {
		const both = task('both', { dueDate: date, completedAt: `${date}T03:00:00Z` });
		const { open, closed } = plan({ dueTasks: [both], completedTasks: [both] });
		expect({ open, closed }).toEqual({ open: [], closed: ['both'] });
	});

	it('does not ask again for a task due today that was completed earlier', () => {
		const early = task('early', { dueDate: date, completedAt: '2027-01-02T03:00:00Z' });
		const { open, closed } = plan({ dueTasks: [early] });
		expect({ open, closed }).toEqual({ open: [], closed: ['early'] });
	});
});
