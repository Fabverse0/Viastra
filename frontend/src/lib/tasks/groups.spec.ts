import { describe, expect, it } from 'vitest';
import type { Area } from '#lib/api/areas.js';
import type { Task, TaskDay } from '#lib/api/tasks.js';
import type { DayItem } from './day';
import { groupByArea, groupByDate, pairShort, withDay } from './groups';

const today = '2026-12-25';
const task = (id: string, fields: Partial<Task> = {}): Task => ({
	id,
	title: id,
	notes: '',
	areaId: null,
	milestoneId: null,
	dueDate: null,
	recurrenceRule: null,
	recurrenceStart: null,
	plan: null,
	completedAt: null,
	createdAt: '',
	updatedAt: '',
	archivedAt: null,
	...fields
});
const item = (of: Task, status: DayItem['status'] = 'open'): DayItem => ({
	task: of,
	occurrenceDate: null,
	status
});
const area = (id: string): Area => ({
	id,
	name: id,
	color: 'blue',
	icon: 'circle',
	archivedAt: null
});

describe('groupByArea', () => {
	const areas = [area('work'), area('home')];
	const areaOf = ({ areaId }: Task) => areas.find(({ id }) => id === areaId);
	const show = (items: DayItem[], stillOpen = ({ status }: DayItem) => status === 'open') =>
		groupByArea(items, areas, areaOf, stillOpen).map((group) => [
			group.area?.id,
			group.items.map((one) => one.task.id).join()
		]);

	it('follows the order of the areas, and puts what is done below', () => {
		expect(
			show([
				item(task('a')),
				item(task('b', { areaId: 'home' }), 'done'),
				item(task('c', { areaId: 'home' })),
				item(task('d', { areaId: 'work' }))
			])
		).toEqual([
			['work', 'd'],
			['home', 'c,b'],
			[undefined, 'a']
		]);
	});

	it('leaves a task in its place that was just ticked', () => {
		const items = [item(task('a'), 'done'), item(task('b'))];
		expect(show(items, () => true)).toEqual([[undefined, 'a,b']]);
	});
});

it('lets two short cards share a row', () => {
	const groups = [1, 1, 1, 5, 1].map((count) => ({
		area: undefined,
		items: Array.from({ length: count }, (_, index) => item(task(String(index))))
	}));
	expect(pairShort(groups)).toEqual([true, true, false, false, false]);
});

describe('groupByDate', () => {
	const run = task('run', { recurrenceRule: 'FREQ=DAILY', recurrenceStart: today });
	const read = task('read', { recurrenceRule: 'FREQ=DAILY', recurrenceStart: today });
	const day: TaskDay = {
		date: today,
		focus: [],
		dueTasks: [],
		plannedTasks: [],
		occurrences: [
			{ task: run, date: today, status: 'open', plan: null, completedAt: null },
			{ task: read, date: today, status: 'done', plan: null, completedAt: '' }
		],
		completedTasks: [],
		overdueTasks: []
	};
	const due = (dueDate: string) => task(dueDate, { dueDate });
	const show = (tasks: Task[]) =>
		groupByDate(tasks, day).map((column) =>
			column.map(({ title, items }) => `${title}: ${items.map((one) => one.task.id).join()}`)
		);

	it('names the days in words', () => {
		expect(
			show([
				due('2027-01-01'),
				due('2026-12-24'),
				due(today),
				task('some day'),
				due('2027-02-03'),
				due('2026-12-26'),
				due('2026-12-20')
			])
		).toEqual([
			['Terlambat: 2026-12-20,2026-12-24', `Hari ini: ${today}`],
			['Besok: 2026-12-26'],
			['Jumat, 1 Januari: 2027-01-01'],
			['Rabu, 3 Februari: 2027-02-03', 'Tanpa tanggal: some day']
		]);
	});

	it('shows a recurring task today only while it is open today', () => {
		expect(show([run, read])).toEqual([['Hari ini: run'], ['Berulang: read']]);
	});

	it('shows the open occurrence of a task, in whichever order they come', () => {
		const run = task('run', { recurrenceRule: 'FREQ=DAILY' });
		const open = { task: run, date: today, status: 'open', plan: null, completedAt: null } as const;
		const done = { ...open, date: '2026-12-24', status: 'done' } as const;
		for (const occurrences of [
			[open, done],
			[done, open]
		]) {
			const columns = groupByDate([run], { date: today, occurrences } as unknown as TaskDay);
			expect(columns[0][0].key).toBe(today);
			expect(columns[0][0].items[0].occurrenceDate).toBe(today);
		}
	});
});

it('adds what belongs to today when the list does not reach that far', () => {
	const run = task('run', { recurrenceRule: 'FREQ=DAILY', recurrenceStart: today });
	const day: TaskDay = {
		date: today,
		focus: [],
		dueTasks: [task('due', { dueDate: today }), task('done', { dueDate: today, completedAt: '' })],
		plannedTasks: [],
		occurrences: [
			{ task: run, date: today, status: 'open', plan: null, completedAt: null },
			{ task: task('skipped'), date: today, status: 'skipped', plan: null, completedAt: null }
		],
		completedTasks: [],
		overdueTasks: [
			task('late', { dueDate: '2026-12-01' }),
			task('other', { dueDate: '2026-12-01' })
		]
	};
	const ids = (listed: string[]) =>
		withDay(
			listed.map((id) => task(id)),
			day,
			({ id }) => id !== 'other'
		).map(({ id }) => id);
	expect(ids(['a', 'due'])).toEqual(['a', 'due', 'late', 'run']);
});
