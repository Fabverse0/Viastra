import { describe, expect, it } from 'vitest';
import type { CalendarEvent } from '#lib/api/calendar.js';
import {
	defaultSpan,
	emptyEventForm,
	endsTooEarly,
	eventChanges,
	eventForm,
	firstDate,
	newEvent,
	occurrenceTimes,
	shownDate,
	withStart
} from './event-form';

const lecture: CalendarEvent = {
	id: 'e1',
	title: 'Kuliah',
	notes: 'Ruang 4',
	areaId: 'a1',
	allDay: false,
	startDate: '2027-01-07',
	startTime: '08:00',
	endDate: '2027-01-07',
	endTime: '09:40',
	startsAt: '2027-01-07T01:00:00Z',
	endsAt: '2027-01-07T02:40:00Z',
	recurrenceRule: 'FREQ=WEEKLY;BYDAY=TH',
	changes: [],
	createdAt: '',
	updatedAt: '',
	archivedAt: null
};
const trip: CalendarEvent = {
	...lecture,
	allDay: true,
	startTime: null,
	endDate: '2027-01-09',
	endTime: null,
	startsAt: null,
	endsAt: null,
	recurrenceRule: null
};
const empty = emptyEventForm({ date: '2027-01-07', start: 300, end: 360 });

describe('a new event', () => {
	it('has the hours that were pointed at', () => {
		expect(empty).toMatchObject({ startDate: '2027-01-07', startTime: '08:00', endTime: '09:00' });
		// The last hour of a day ends on the next.
		expect(emptyEventForm({ date: '2027-01-07', start: 1380, end: 1440 })).toMatchObject({
			startTime: '02:00',
			endDate: '2027-01-08',
			endTime: '03:00'
		});
	});

	it('sends hours only for an event that has them', () => {
		expect(newEvent({ ...empty, title: ' Rapat ' })).toEqual({
			title: 'Rapat',
			notes: '',
			areaId: null,
			allDay: false,
			startDate: '2027-01-07',
			startTime: '08:00',
			endDate: '2027-01-07',
			endTime: '09:00',
			recurrenceRule: null
		});
		const whole = newEvent({ ...empty, allDay: true, endDate: '2027-01-08' });
		expect(whole).toMatchObject({ allDay: true, startDate: '2027-01-07', endDate: '2027-01-08' });
		expect(whole).not.toHaveProperty('startTime');
	});

	it('starts on the first date that the rule has', () => {
		const repeat = { frequency: 'WEEKLY', interval: 1, weekdays: ['MO'], until: '' } as const;
		const form = {
			...empty,
			schedule: 'repeat' as const,
			repeat: { ...repeat, weekdays: [...repeat.weekdays] },
			endDate: '2027-01-08'
		};
		expect(firstDate(form)).toBe('2027-01-11');
		expect(newEvent(form)).toMatchObject({
			startDate: '2027-01-11',
			endDate: '2027-01-12',
			recurrenceRule: 'FREQ=WEEKLY;BYDAY=MO'
		});
	});
});

describe('changing an event', () => {
	const form = eventForm(lecture);

	it('finds nothing in a form that was just opened', () => {
		expect(eventChanges(lecture, form)).toEqual({});
		expect(eventChanges(trip, eventForm(trip))).toEqual({});
	});

	it('sends only what differs', () => {
		expect(eventChanges(lecture, { ...form, endTime: '10:00', areaId: '' })).toEqual({
			endTime: '10:00',
			areaId: null
		});
	});

	it('sends both dates when it moves', () => {
		expect(eventChanges(lecture, { ...form, ...withStart(form, '2027-01-14', '08:00') })).toEqual({
			startDate: '2027-01-14',
			endDate: '2027-01-14'
		});
	});

	it('sends all of it when it turns into whole days, or back', () => {
		expect(eventChanges(lecture, { ...form, allDay: true })).toEqual({
			allDay: true,
			startDate: '2027-01-07',
			endDate: '2027-01-07'
		});
		expect(eventChanges(trip, { ...eventForm(trip), allDay: false })).toEqual({
			allDay: false,
			startDate: '2027-01-07',
			startTime: '09:00',
			endDate: '2027-01-09',
			endTime: '10:00'
		});
	});

	it('stops repeating, and leaves a rule alone that the form cannot show', () => {
		expect(eventChanges(lecture, { ...form, schedule: 'once' })).toEqual({ recurrenceRule: null });
		const odd = { ...lecture, recurrenceRule: 'FREQ=MONTHLY;BYDAY=1TH' };
		expect(eventForm(odd).schedule).toBe('custom');
		expect(eventChanges(odd, eventForm(odd))).toEqual({});
	});
});

describe('start and end', () => {
	it('move together', () => {
		expect(withStart(empty, '2027-01-08', '23:30')).toEqual({
			startDate: '2027-01-08',
			startTime: '23:30',
			endDate: '2027-01-08',
			endTime: '00:30'
		});
		// Half past two and one hour later is after 03.00, so the next day.
		expect(withStart(empty, '2027-01-08', '02:30')).toMatchObject({
			endDate: '2027-01-09',
			endTime: '03:30'
		});
	});

	it('leave the end alone while a field is empty', () => {
		expect(withStart(empty, '', '08:00')).toMatchObject({ startDate: '', endDate: '2027-01-07' });
		expect(withStart(empty, '2027-01-08', '')).toMatchObject({ startTime: '', endTime: '09:00' });
	});

	it('are in the wrong order', () => {
		expect(endsTooEarly(empty)).toBe(false);
		expect(endsTooEarly({ ...empty, endTime: '08:00' })).toBe(true);
		expect(endsTooEarly({ ...empty, startTime: '23:00', endTime: '01:00' })).toBe(false);
		expect(endsTooEarly({ ...empty, startTime: '23:00', endTime: '04:00' })).toBe(true);
		expect(endsTooEarly({ ...empty, allDay: true, endTime: '08:00' })).toBe(false);
		expect(endsTooEarly({ ...empty, allDay: true, endDate: '2027-01-06' })).toBe(true);
	});
});

describe('where a form opens', () => {
	it('proposes the next whole hour today, and the morning on another day', () => {
		expect(defaultSpan('2027-01-07', '2027-01-07', 680)).toEqual({
			date: '2027-01-07',
			start: 720,
			end: 780
		});
		expect(defaultSpan('2027-01-07', '2027-01-07', 1430).start).toBe(1380);
		expect(defaultSpan('2027-01-08', '2027-01-07', 680).start).toBe(360);
	});

	it('allows metadata edits with an unchanged time range during a repeated hour', () => {
		const event = { ...lecture, startTime: '01:45', endTime: '01:15' };
		const form = eventForm(event);
		expect(endsTooEarly(form, { title: 'Updated' })).toBe(false);
		expect(endsTooEarly({ ...form, endTime: '01:20' }, { endTime: '01:20' })).toBe(true);
	});

	it('knows where one occurrence is', () => {
		const night = { ...lecture, startTime: '23:00', endDate: '2027-01-08', endTime: '04:00' };
		expect(occurrenceTimes(night, '2027-01-21')).toEqual({
			startDate: '2027-01-21',
			startTime: '23:00',
			endDate: '2027-01-22',
			endTime: '04:00'
		});
		const move = { ...lecture, startDate: '2027-01-22', endDate: '2027-01-22' };
		const changes = [{ occurrenceDate: '2027-01-21', cancelled: false, move }];
		expect(occurrenceTimes({ ...lecture, changes }, '2027-01-21')).toMatchObject({
			startDate: '2027-01-22',
			startTime: '08:00'
		});
	});

	it('shows a link to a repeating event on its next date', () => {
		expect(shownDate(lecture, '2027-01-08')).toBe('2027-01-14');
		expect(shownDate(lecture, '2026-01-08')).toBe('2027-01-07');
		expect(shownDate(trip, '2028-01-08')).toBe('2027-01-07');
		const over = { ...lecture, recurrenceRule: 'FREQ=WEEKLY;BYDAY=TH;UNTIL=20270114' };
		expect(shownDate(over, '2027-02-08')).toBe('2027-01-07');
	});

	it('chooses an actual occurrence after cancellations and moves', () => {
		const cancelled = { occurrenceDate: '2027-01-07', cancelled: true, move: null };
		const shift = { ...lecture, startDate: '2027-01-16', endDate: '2027-01-16' };
		const moved = { occurrenceDate: '2027-01-14', cancelled: false, move: shift };
		const movedLater = { ...moved, move: { ...shift, startDate: '2027-02-01' } };
		expect(shownDate({ ...lecture, changes: [cancelled] }, '2027-01-07')).toBe('2027-01-14');
		expect(shownDate({ ...lecture, changes: [cancelled, moved] }, '2027-01-07')).toBe('2027-01-16');
		expect(shownDate({ ...lecture, changes: [cancelled, movedLater] }, '2027-01-07')).toBe(
			'2027-01-21'
		);
	});

	it('does not open a start date that was called off or moved', () => {
		const counted = { ...lecture, recurrenceRule: 'FREQ=WEEKLY;BYDAY=TH;COUNT=4' };
		const cancelled = { occurrenceDate: '2027-01-07', cancelled: true, move: null };
		const shift = { ...lecture, startDate: '2027-01-09', endDate: '2027-01-09' };
		const moved = { occurrenceDate: '2027-01-07', cancelled: false, move: shift };
		const shown = (changes: CalendarEvent['changes'], rule = counted) =>
			shownDate({ ...rule, changes }, '2027-01-05');
		expect(shown([moved])).toBe('2027-01-09');
		expect(shown([cancelled])).toBe('2027-01-05');
		const later = { ...moved, occurrenceDate: '2027-01-14' };
		expect(shown([cancelled, later])).toBe('2027-01-09');
		const onlyOne = { ...lecture, recurrenceRule: 'FREQ=WEEKLY;BYDAY=TH;UNTIL=20270107' };
		expect(shown([cancelled], onlyOne)).toBe('2027-01-05');
	});
});
