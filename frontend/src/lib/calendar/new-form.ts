import type { CreateTaskInput } from '#lib/api/tasks.js';
import { emptyEventForm, timesOf, type EventForm, type Span } from './event-form';

/** The form for something new, which can also be a task with a plan. */
export type NewForm = EventForm & { kind: 'event' | 'task' };

export const blankForm = (span: Span): NewForm => ({ ...emptyEventForm(span), kind: 'event' });

/** The fields that were changed, so that an untouched form can be told apart. */
export function newFormChanges(blank: NewForm, form: NewForm): Partial<NewForm> {
	const text = (value: unknown) => JSON.stringify(value);
	return Object.fromEntries(
		Object.entries(form).filter(
			([field, value]) => text(value) !== text(blank[field as keyof NewForm])
		)
	);
}

/** Moves a form to a place that was pointed at, with everything else that was typed. */
export const placedForm = (form: NewForm, span: Span): NewForm => ({
	...form,
	allDay: false,
	...timesOf(span)
});

export function newPlannedTask(form: NewForm): CreateTaskInput {
	const { title, notes, areaId, startDate, startTime, endTime } = form;
	return {
		title: title.trim(),
		notes,
		areaId: areaId || null,
		plan: { date: startDate, startTime, endTime }
	};
}
