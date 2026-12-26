import { expect, it } from 'vitest';
import { blankForm, newFormChanges, newPlannedTask, placedForm } from './new-form';

const blank = blankForm({ date: '2027-01-07', start: 300, end: 360 });

it('knows what was typed', () => {
	expect(newFormChanges(blank, blankForm({ date: '2027-01-07', start: 300, end: 360 }))).toEqual(
		{}
	);
	expect(newFormChanges(blank, { ...blank, title: 'Rapat', kind: 'task' })).toEqual({
		title: 'Rapat',
		kind: 'task'
	});
});

it('keeps the text when another hour is pointed at', () => {
	const typed = { ...blank, title: 'Rapat', allDay: true };
	expect(placedForm(typed, { date: '2027-01-08', start: 0, end: 30 })).toMatchObject({
		title: 'Rapat',
		allDay: false,
		startDate: '2027-01-08',
		startTime: '03:00',
		endTime: '03:30'
	});
});

it('makes a task with a plan and without a due date', () => {
	expect(newPlannedTask({ ...blank, kind: 'task', title: ' Tulis ', areaId: 'a1' })).toEqual({
		title: 'Tulis',
		notes: '',
		areaId: 'a1',
		plan: { date: '2027-01-07', startTime: '08:00', endTime: '09:00' }
	});
});
