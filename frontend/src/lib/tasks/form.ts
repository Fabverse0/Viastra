import type { CreateTaskInput, PatchTaskInput, Task } from '#lib/api/tasks.js';
import { buildRule, nextDate, parseRule, type Repeat } from './recurrence';

export type TaskForm = {
	title: string;
	notes: string;
	/** Empty for no area. */
	areaId: string;
	/** Custom keeps a rule that the form cannot show. */
	schedule: 'once' | 'repeat' | 'custom';
	/** Empty for no due date. */
	dueDate: string;
	repeat: Repeat;
	start: string;
};

export function emptyTaskForm(today: string): TaskForm {
	return {
		title: '',
		notes: '',
		areaId: '',
		schedule: 'once',
		dueDate: '',
		repeat: { frequency: 'DAILY', interval: 1, weekdays: [], until: '' },
		start: today
	};
}

export function taskForm(task: Task, today: string): TaskForm {
	const empty = emptyTaskForm(today);
	const repeat = task.recurrenceRule === null ? undefined : parseRule(task.recurrenceRule);
	return {
		title: task.title,
		notes: task.notes,
		areaId: task.areaId ?? '',
		schedule: repeat === undefined ? 'once' : repeat ? 'repeat' : 'custom',
		dueDate: task.dueDate ?? '',
		repeat: repeat ?? empty.repeat,
		start: task.recurrenceStart ?? today
	};
}

export function newTask(form: TaskForm, milestoneId?: string): CreateTaskInput {
	return {
		title: form.title.trim(),
		notes: form.notes,
		...(milestoneId ? { milestoneId } : { areaId: form.areaId || null }),
		...(form.schedule === 'repeat'
			? { recurrenceRule: buildRule(form.repeat), recurrenceStart: form.start }
			: { dueDate: form.dueDate || null })
	};
}

/**
 * Where a changed rule starts when its start is in the past and was left alone. The days before
 * today keep their old dates. Within the same rhythm the dates to come stay where they were, for
 * example on the 15th; another rhythm starts today.
 */
export function movedStart(task: Task, form: TaskForm, today: string): string | undefined {
	const { recurrenceRule: rule, recurrenceStart: start } = task;
	if (form.schedule !== 'repeat' || rule === null || start === null) return undefined;
	if (form.start !== start || start >= today || buildRule(form.repeat) === rule) return undefined;
	const before = parseRule(rule);
	const { frequency, interval } = form.repeat;
	if (before?.frequency !== frequency || before.interval !== interval) return today;
	return nextDate(form.repeat, start, today);
}

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function taskChanges(task: Task, form: TaskForm, today: string): PatchTaskInput {
	const changes: PatchTaskInput = {};
	const title = form.title.trim();
	if (title !== task.title) changes.title = title;
	if (form.notes !== task.notes) changes.notes = form.notes;
	const areaId = form.areaId || null;
	if (!task.milestoneId && areaId !== task.areaId) changes.areaId = areaId;

	if (form.schedule === 'once') {
		const dueDate = form.dueDate || null;
		if (task.recurrenceRule !== null) changes.recurrenceRule = null;
		if (dueDate !== task.dueDate) changes.dueDate = dueDate;
		return changes;
	}

	const rule = form.schedule === 'custom' ? task.recurrenceRule : buildRule(form.repeat);
	if (task.recurrenceRule === null) {
		if (task.dueDate !== null) changes.dueDate = null;
		if (task.completedAt !== null) changes.completed = false;
	}
	const start = movedStart(task, form, today) ?? form.start;
	if (rule !== task.recurrenceRule || start !== task.recurrenceStart) {
		// Always together. Without a start the backend chooses today, which can move every date.
		changes.recurrenceRule = rule;
		changes.recurrenceStart = start;
	}
	return changes;
}
