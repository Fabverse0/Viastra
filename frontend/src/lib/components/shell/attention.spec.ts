import { describe, expect, it } from 'vitest';
import type { AiProposal } from '#lib/api/ai.js';
import type { InboxItem } from '#lib/api/inbox.js';
import type { Task, TaskDay } from '#lib/api/tasks.js';
import { summarize } from './attention';

const task = (id: string, changes: Partial<Task> = {}) =>
	({ id, title: id, completedAt: null, dueDate: '2027-01-04', ...changes }) as Task;

const day = (changes: Partial<TaskDay> = {}): TaskDay => ({
	date: '2027-01-04',
	focus: [],
	dueTasks: [],
	plannedTasks: [],
	occurrences: [],
	completedTasks: [],
	overdueTasks: [],
	...changes
});

const item = { id: 'i' } as InboxItem;

const none = { proposals: [], nextCursor: null };

describe('summarize', () => {
	it('counts open tasks of today once, also when they are a focus', () => {
		const focus = task('a');
		const { openToday } = summarize(
			day({
				focus: [focus, task('b', { completedAt: '2027-01-04T01:00:00Z' })],
				dueTasks: [focus, task('c')],
				occurrences: [
					{ task: task('d'), date: '2027-01-04', status: 'open', plan: null, completedAt: null },
					{ task: task('e'), date: '2027-01-04', status: 'skipped', plan: null, completedAt: null }
				]
			}),
			{ items: [], nextCursor: null },
			none
		);
		expect(openToday).toBe(3);
	});

	it('keeps late tasks out of the count of today, but names them', () => {
		const late = task('late', { dueDate: '2027-01-01' });
		const result = summarize(day({ overdueTasks: [late] }), { items: [], nextCursor: null }, none);
		expect(result.openToday).toBe(0);
		expect(result.late).toEqual([late]);
	});

	it('says when the Inbox holds more than was loaded', () => {
		expect(summarize(day(), { items: [item], nextCursor: null }, none)).toMatchObject({
			inbox: 1,
			inboxMore: false
		});
		expect(summarize(day(), { items: [item], nextCursor: 'x' }, none).inboxMore).toBe(true);
	});

	it('counts the proposals of AI that wait for a decision', () => {
		const proposal = { id: 'p' } as AiProposal;
		const inbox = { items: [], nextCursor: null };
		expect(summarize(day(), inbox, { proposals: [proposal], nextCursor: null })).toMatchObject({
			proposals: 1,
			proposalsMore: false
		});
		expect(summarize(day(), inbox, { proposals: [proposal], nextCursor: 'x' }).proposalsMore).toBe(
			true
		);
	});
});
