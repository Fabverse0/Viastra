import { describe, expect, it } from 'vitest';
import type {
	OccurrencePlan,
	OccurrenceStatus,
	Task,
	TaskDay,
	TaskOccurrence
} from '#lib/api/tasks.js';
import { dayWords, doneTasks, planDay, withFocus } from './day';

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
		plan: null,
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
	plan: null,
	completedAt: status === 'done' ? `${date}T03:00:00Z` : null
});
/** An occurrence of another day that is on this one now. */
const moved = (of: Task, plan: OccurrencePlan, status: OccurrenceStatus = 'open') => ({
	...occurrence(of, status),
	date: '2027-01-01',
	plan
});

const dayWith = (fields: Partial<TaskDay>): TaskDay => ({
	date,
	focus: [],
	dueTasks: [],
	plannedTasks: [],
	occurrences: [],
	completedTasks: [],
	overdueTasks: [],
	...fields
});

function plan(day: Partial<TaskDay>) {
	const result = planDay(dayWith(day));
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
		expect(result.focus).toEqual([{ task: run, occurrenceDate: date, status: 'done', plan: null }]);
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

	it('lists a task once that was done as recurring and is now due today', () => {
		const changed = task('changed', { dueDate: date });
		const { result, open, closed } = plan({
			dueTasks: [changed],
			occurrences: [occurrence(changed, 'done')]
		});
		expect({ open, closed }).toEqual({ open: ['changed'], closed: [] });
		expect(result.open[0].occurrenceDate).toBeNull();
	});

	it('takes the status of a focus task that no longer recurs from the task', () => {
		const changed = task('changed');
		const { result } = plan({ focus: [changed], occurrences: [occurrence(changed, 'done')] });
		expect(result.focus).toEqual([
			{ task: changed, occurrenceDate: null, status: 'open', plan: null }
		]);
	});

	it('does not ask today for a task without a date that no longer recurs', () => {
		const changed = task('changed');
		const { open, closed } = plan({ occurrences: [occurrence(changed, 'done')] });
		expect({ open, closed }).toEqual({ open: [], closed: ['changed'] });
	});

	it('lists tasks that are planned for the day after those that are due', () => {
		const planned = task('planned', { plan: { date, startTime: '19:00', endTime: '20:00' } });
		const ready = task('ready', { completedAt: '2027-01-03T03:00:00Z' });
		const { open, closed } = plan({
			dueTasks: [task('due', { dueDate: date })],
			plannedTasks: [planned, ready],
			occurrences: [occurrence(recurring('run'), 'open')]
		});
		expect({ open, closed }).toEqual({ open: ['due', 'planned', 'run'], closed: ['ready'] });
	});

	it('ticks a moved occurrence under the date that the rule gave it', () => {
		const run = recurring('run');
		const { result } = plan({
			occurrences: [moved(run, { date, startTime: null, endTime: null })]
		});
		expect(result.open[0]).toMatchObject({ occurrenceDate: '2027-01-01', status: 'open' });
	});

	it('lists both the open occurrence and the completed occurrence moved here', () => {
		const run = recurring('run');
		const done = moved(run, { date, startTime: null, endTime: null }, 'done');
		for (const occurrences of [
			[done, occurrence(run, 'open')],
			[occurrence(run, 'open'), done]
		]) {
			const { result, open, closed } = plan({ occurrences });
			expect({ open, closed }).toEqual({ open: ['run'], closed: ['run'] });
			expect(result.open[0].occurrenceDate).toBe(date);
			expect(result.closed[0].occurrenceDate).toBe(done.date);
			const focused = plan({ focus: [run], occurrences }).result;
			expect(focused.focus[0].occurrenceDate).toBe(date);
			expect(focused.open).toEqual([]);
			expect(focused.closed[0].occurrenceDate).toBe(done.date);
		}
	});

	it('reopens the occurrence of the day when none is open', () => {
		const run = recurring('run');
		const own = occurrence(run, 'done');
		const other = moved(run, { date, startTime: null, endTime: null }, 'done');
		for (const occurrences of [
			[own, other],
			[other, own]
		]) {
			expect(plan({ focus: [run], occurrences }).result.focus[0].occurrenceDate).toBe(date);
		}
	});
});

describe('dayWords', () => {
	const words = (day: Partial<TaskDay>) =>
		planDay(dayWith(day)).open.map((item) => dayWords(item, date));

	it('gives the hours of a plan for this day', () => {
		const hours = { startTime: '23:00', endTime: '01:00' };
		expect(
			words({
				dueTasks: [
					task('now', { dueDate: date, plan: { date, ...hours } }),
					task('tomorrow', { dueDate: date, plan: { date: '2027-01-05', ...hours } }),
					task('never', { dueDate: date })
				]
			})
		).toEqual([['23.00 sampai 01.00'], [], []]);
	});

	it('says from which day an occurrence was moved', () => {
		const run = recurring('run');
		expect(
			words({ occurrences: [moved(run, { date, startTime: '06:00', endTime: '07:00' })] })
		).toEqual([['06.00 sampai 07.00', 'Dipindah dari Jumat, 1 Januari']]);
		expect(words({ occurrences: [moved(run, { date, startTime: null, endTime: null })] })).toEqual([
			['Dipindah dari Jumat, 1 Januari']
		]);
	});

	it('does not call an occurrence moved that only got hours', () => {
		const run = { ...occurrence(recurring('run'), 'open') };
		const plan = { date, startTime: '06:00', endTime: '07:00' };
		expect(words({ occurrences: [{ ...run, plan }] })).toEqual([['06.00 sampai 07.00']]);
	});
});

describe('doneTasks', () => {
	const ids = (fields: Partial<TaskDay>) => doneTasks(dayWith(fields)).map(({ id }) => id);

	it('leaves out what was completed on another day', () => {
		const early = task('early', { dueDate: date, completedAt: '2027-01-02T03:00:00Z' });
		expect(ids({ dueTasks: [early], focus: [early] })).toEqual([]);
	});

	it('lists completed tasks and done occurrences, each once', () => {
		const both = task('both', { completedAt: `${date}T03:00:00Z` });
		expect(
			ids({
				completedTasks: [both],
				occurrences: [
					occurrence(both, 'done'),
					occurrence(recurring('run'), 'done'),
					occurrence(recurring('open'), 'open'),
					occurrence(recurring('skipped'), 'skipped')
				]
			})
		).toEqual(['both', 'run']);
	});
});

describe('withFocus', () => {
	it('continues from the saved focus', () => {
		const day = dayWith({ focus: [task('old')], dueTasks: [task('due')] });
		const changed = withFocus(day, { date, focus: [task('old'), task('new')] });
		expect(changed.focus.map(({ id }) => id)).toEqual(['old', 'new']);
		expect(changed.dueTasks).toBe(day.dueTasks);
	});

	it('ignores the focus of another day', () => {
		const day = dayWith({ focus: [task('old')] });
		expect(withFocus(day, { date: '2027-01-05', focus: [] })).toBe(day);
	});
});
