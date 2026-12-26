import { describe, expect, it } from 'vitest';
import type { Task } from '#lib/api/tasks.js';
import {
	emptyTaskForm,
	movedStart,
	newTask,
	taskChanges as changesOn,
	taskForm,
	type TaskForm
} from './form';

const once: Task = {
	id: 'once',
	title: 'Read',
	notes: '',
	areaId: 'area',
	milestoneId: null,
	dueDate: '2027-01-04',
	recurrenceRule: null,
	recurrenceStart: null,
	plan: null,
	completedAt: null,
	createdAt: '',
	updatedAt: '',
	archivedAt: null
};
const weekly: Task = {
	...once,
	id: 'weekly',
	dueDate: null,
	recurrenceRule: 'FREQ=WEEKLY;BYDAY=MO',
	recurrenceStart: '2027-01-04'
};
const custom: Task = { ...weekly, id: 'custom', recurrenceRule: 'FREQ=MONTHLY;BYDAY=2MO' };
const today = '2027-02-03';
const taskChanges = (task: Task, form: TaskForm) => changesOn(task, form, today);

describe('newTask', () => {
	it('sends a single task without a rule', () => {
		const form = { ...emptyTaskForm(today), title: '  Read ', dueDate: today };
		expect(newTask(form)).toEqual({ title: 'Read', notes: '', areaId: null, dueDate: today });
	});

	it('sends a recurring task without the due date that was filled in before', () => {
		const form = {
			...emptyTaskForm(today),
			title: 'Run',
			dueDate: today,
			schedule: 'repeat' as const
		};
		expect(newTask(form)).toEqual({
			title: 'Run',
			notes: '',
			areaId: null,
			recurrenceRule: 'FREQ=DAILY',
			recurrenceStart: today
		});
	});

	it('leaves the area to the goal of a milestone', () => {
		const form = { ...emptyTaskForm(today), title: 'Read', areaId: 'area' };
		expect(newTask(form, 'milestone')).toEqual({
			title: 'Read',
			notes: '',
			milestoneId: 'milestone',
			dueDate: null
		});
	});
});

describe('taskChanges', () => {
	it.each([once, weekly, custom])('sends nothing for the untouched task $id', (task) => {
		expect(taskChanges(task, taskForm(task, today))).toEqual({});
	});

	it('sends only what changed', () => {
		const form = { ...taskForm(once, today), title: 'Read more', dueDate: '' };
		expect(taskChanges(once, form)).toEqual({ title: 'Read more', dueDate: null });
	});

	it('starts changed weekdays on the first date that fits', () => {
		const form = taskForm(weekly, today);
		form.repeat = { ...form.repeat, weekdays: ['MO', 'TH'] };
		expect(taskChanges(weekly, form)).toEqual({
			recurrenceRule: 'FREQ=WEEKLY;BYDAY=MO,TH',
			recurrenceStart: '2027-02-04'
		});
	});

	it('keeps the day of the month when only the last day changes', () => {
		const monthly = { ...weekly, recurrenceRule: 'FREQ=MONTHLY', recurrenceStart: '2027-01-15' };
		const form = taskForm(monthly, today);
		form.repeat = { ...form.repeat, until: '2027-12-31' };
		expect(taskChanges(monthly, form)).toEqual({
			recurrenceRule: 'FREQ=MONTHLY;UNTIL=20271231',
			recurrenceStart: '2027-02-15'
		});
	});

	it('starts another rhythm today', () => {
		const form = taskForm(weekly, today);
		form.repeat = { ...form.repeat, interval: 2 };
		expect(movedStart(weekly, form, today)).toBe(today);
		expect(taskChanges(weekly, form).recurrenceStart).toBe(today);
	});

	it('leaves a start alone that is still to come or was chosen', () => {
		const later = { ...weekly, recurrenceStart: '2027-03-01' };
		const form = taskForm(later, today);
		form.repeat = { ...form.repeat, interval: 2 };
		expect(movedStart(later, form, today)).toBeUndefined();
		expect(taskChanges(later, form).recurrenceStart).toBe('2027-03-01');
		expect(movedStart(weekly, { ...form, start: '2027-01-11' }, today)).toBeUndefined();
	});

	it('sends the rule along with a new start', () => {
		const form = { ...taskForm(weekly, today), start: '2027-03-01' };
		expect(taskChanges(weekly, form)).toEqual({
			recurrenceRule: 'FREQ=WEEKLY;BYDAY=MO',
			recurrenceStart: '2027-03-01'
		});
	});

	it('clears the due date and the completion of a task that starts to recur', () => {
		const done = { ...once, completedAt: '2027-01-04T03:00:00Z' };
		const form = { ...taskForm(done, today), schedule: 'repeat' as const };
		expect(taskChanges(done, form)).toEqual({
			dueDate: null,
			completed: false,
			recurrenceRule: 'FREQ=DAILY',
			recurrenceStart: today
		});
	});

	it('clears the rule of a task that stops recurring', () => {
		const form = { ...taskForm(weekly, today), schedule: 'once' as const, dueDate: today };
		expect(taskChanges(weekly, form)).toEqual({ recurrenceRule: null, dueDate: today });
	});

	it('keeps a rule that the form cannot show, also with a new start', () => {
		const form = { ...taskForm(custom, today), start: '2027-03-01' };
		expect(form.schedule).toBe('custom');
		expect(taskChanges(custom, form)).toEqual({
			recurrenceRule: 'FREQ=MONTHLY;BYDAY=2MO',
			recurrenceStart: '2027-03-01'
		});
	});

	it('never sends the area of a task that belongs to a milestone', () => {
		const linked = { ...once, areaId: null, milestoneId: 'milestone' };
		expect(taskChanges(linked, { ...taskForm(linked, today), areaId: 'area' })).toEqual({});
	});
});
