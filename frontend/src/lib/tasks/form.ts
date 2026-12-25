import type { CreateTaskInput, PatchTaskInput, Task } from '#lib/api/tasks.js';
import { buildRule, parseRule, type Repeat } from './recurrence';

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

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function taskChanges(task: Task, form: TaskForm): PatchTaskInput {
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
	// Without a start, the backend lets a new rule begin today and keeps the past as it was.
	if (form.start !== task.recurrenceStart) {
		changes.recurrenceRule = rule;
		changes.recurrenceStart = form.start;
	} else if (rule !== task.recurrenceRule) {
		changes.recurrenceRule = rule;
	}
	return changes;
}
