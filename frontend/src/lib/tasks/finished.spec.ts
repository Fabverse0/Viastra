import { expect, it } from 'vitest';
import type { Task, TaskDay } from '#lib/api/tasks.js';
import type { TimelineItem } from '#lib/api/timeline.js';
import { clusters, countWeek, finishedOn } from './finished';

const task = (id: string, completedAt: string | null = null) => ({ id, completedAt }) as Task;

it('puts finished tasks and occurrences on the line, each once', () => {
	const day = {
		completedTasks: [task('late', '2027-01-05T18:00:00Z'), task('both', '2027-01-05T02:00:00Z')],
		occurrences: [
			{ task: task('both'), status: 'done', completedAt: '2027-01-05T02:00:00Z' },
			{ task: task('run'), status: 'done', completedAt: '2027-01-04T23:00:00Z' },
			{ task: task('open'), status: 'open', completedAt: null }
		]
	} as TaskDay;
	expect(finishedOn(day, 'Asia/Jakarta').map((one) => [one.task.id, one.position])).toEqual([
		['run', 0.125],
		['both', 0.25],
		['late', 22 / 24]
	]);
});

it('puts dots together that are too close', () => {
	const at = (position: number) => ({ task: task(''), at: new Date(), position });
	expect(clusters([0.1, 0.12, 0.14, 0.3].map(at), 0.05).map(({ length }) => length)).toEqual([
		3, 1
	]);
});

it('counts finished tasks for seven days, also those without any', () => {
	const item = (day: string, type = 'task.completed') => ({ day, type }) as TimelineItem;
	const week = countWeek(
		[
			item('2027-01-07'),
			item('2027-01-07'),
			item('2027-01-02'),
			item('2027-01-07', 'note.created')
		],
		'2027-01-07'
	);
	expect(week.map(({ count }) => count)).toEqual([0, 1, 0, 0, 0, 0, 2]);
	expect(week[0].date).toBe('2027-01-01');
});
