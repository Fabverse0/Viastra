import { describe, expect, it } from 'vitest';
import type { Calendar, CalendarEventItem, CalendarTask, Deadline } from '#lib/api/calendar.js';
import { collectEntries, dayEntries, hourSegments, isShown, type Entry } from './entries';

const event = (over: Partial<CalendarEventItem> = {}): CalendarEventItem =>
	({
		id: 'e1',
		title: 'Kuliah',
		areaId: 'a1',
		allDay: false,
		startDate: '2026-12-25',
		startTime: '08:00',
		endDate: '2026-12-25',
		endTime: '09:40',
		startsAt: '2026-12-25T01:00:00Z',
		endsAt: '2026-12-25T02:40:00Z',
		occurrenceDate: null,
		moved: false,
		...over
	}) as CalendarEventItem;
const allDay = (startDate: string, endDate: string, over: Partial<CalendarEventItem> = {}) =>
	event({
		id: 'e2',
		title: 'Libur',
		allDay: true,
		startDate,
		endDate,
		startTime: null,
		endTime: null,
		startsAt: null,
		endsAt: null,
		...over
	} as Partial<CalendarEventItem>);
const task = (over: Partial<CalendarTask> = {}): CalendarTask => ({
	id: 't1',
	title: 'Tulis test',
	areaId: null,
	milestoneId: null,
	status: 'open',
	date: '2026-12-25',
	startTime: '15:00',
	endTime: '17:00',
	startsAt: '2026-12-25T08:00:00Z',
	endsAt: '2026-12-25T10:00:00Z',
	occurrenceDate: null,
	moved: false,
	...over
});
const deadline = (over: Partial<Deadline> = {}): Deadline =>
	({
		type: 'task',
		id: 't1',
		goalId: null,
		title: 'Tulis test',
		areaId: null,
		date: '2026-12-25',
		done: false,
		...over
	}) as Deadline;
const calendar = (over: Partial<Calendar>): Calendar => ({
	from: '2026-11-30',
	to: '2027-01-10',
	events: [],
	tasks: [],
	deadlines: [],
	...over
});
const titles = (entries: Entry[]) => entries.map(({ title }) => title);

describe('the entries of a day', () => {
	it('puts what has no hours first, then by the clock of a day that starts at 03.00', () => {
		const entries = collectEntries(
			calendar({
				events: [
					event({ id: 'late', title: 'Nonton', startTime: '01:00', endTime: '02:00' }),
					event(),
					allDay('2026-12-24', '2026-12-26')
				],
				tasks: [task()],
				deadlines: [
					deadline({ type: 'goal', id: 'g1', goalId: 'g1', title: 'Lulus' } as Partial<Deadline>)
				]
			})
		);
		expect(titles(dayEntries(entries, '2026-12-25'))).toEqual([
			'Lulus',
			'Libur',
			'Kuliah',
			'Tulis test',
			'Nonton'
		]);
		expect(titles(dayEntries(entries, '2026-12-26'))).toEqual(['Libur']);
	});

	it('has something that runs past 03.00 on both days, and what ends then on one', () => {
		const night = event({ startTime: '23:00', endDate: '2026-12-26', endTime: '05:00' });
		const sharp = event({ id: 'e3', startTime: '23:00', endDate: '2026-12-26', endTime: '03:00' });
		const plan = task({ startTime: '02:00', endTime: '04:00' });
		const entries = collectEntries(calendar({ events: [night, sharp], tasks: [plan] }));
		expect(dayEntries(entries, '2026-12-25').map(({ id }) => id)).toEqual(['e1', 'e3', 't1']);
		expect(dayEntries(entries, '2026-12-26').map(({ id }) => id)).toEqual(['e1', 't1']);
	});

	it('names every occurrence apart, also two on one day', () => {
		const entries = collectEntries(
			calendar({
				events: [
					event({ occurrenceDate: '2026-12-18', moved: true }),
					event({ occurrenceDate: '2026-12-25' })
				],
				tasks: [task({ occurrenceDate: '2026-12-25' }), task({ occurrenceDate: '2026-12-24' })]
			})
		);
		expect(new Set(entries.map(({ key }) => key)).size).toBe(4);
	});

	it('shows a task that is planned on the day it is due once', () => {
		const same = collectEntries(calendar({ tasks: [task()], deadlines: [deadline()] }));
		expect(same).toHaveLength(1);
		expect(same[0]).toMatchObject({ kind: 'task', dueToday: true });

		const other = collectEntries(
			calendar({ tasks: [task()], deadlines: [deadline({ date: '2026-12-28' })] })
		);
		expect(other.map(({ kind }) => kind)).toEqual(['task', 'deadline']);
	});

	it('hides chosen areas, and only things without an area for none', () => {
		const [lecture, plan] = collectEntries(calendar({ events: [event()], tasks: [task()] }));
		expect([isShown(lecture, ['a1']), isShown(plan, ['a1'])]).toEqual([false, true]);
		expect([isShown(lecture, ['']), isShown(plan, [''])]).toEqual([true, false]);
	});
});

describe('the blocks of a day', () => {
	const segments = (item: CalendarEventItem, day: string) =>
		hourSegments(collectEntries(calendar({ events: [item] })), day).map(
			({ start, end, startsBefore, endsAfter }) => [start, end, startsBefore, endsAfter]
		);

	it('is there from start to end', () => {
		expect(segments(event(), '2026-12-25')).toEqual([[300, 400, false, false]]);
	});

	it('is cut at 03.00 and goes on the next day', () => {
		const night = event({ startTime: '23:00', endDate: '2026-12-26', endTime: '05:00' });
		expect(segments(night, '2026-12-25')).toEqual([[1200, 1440, false, true]]);
		expect(segments(night, '2026-12-26')).toEqual([[0, 120, true, false]]);
	});

	it('fills the days in between', () => {
		const trip = event({ startTime: '20:00', endDate: '2026-12-27', endTime: '10:00' });
		expect(segments(trip, '2026-12-26')).toEqual([[0, 1440, true, true]]);
	});

	it('reads an end at 03:00 as the end of the day before', () => {
		const sharp = event({ startTime: '23:00', endDate: '2026-12-26', endTime: '03:00' });
		expect(segments(sharp, '2026-12-25')).toEqual([[1200, 1440, false, false]]);
		expect(segments(sharp, '2026-12-26')).toEqual([]);
	});

	it('still draws an event in the hour that the clock shows twice', () => {
		const twice = event({ startTime: '02:30', endTime: '02:30' });
		expect(segments(twice, '2026-12-25')).toEqual([[1410, 1440, false, false]]);
	});

	it('leaves out what lasts whole days', () => {
		expect(segments(allDay('2026-12-25', '2026-12-25'), '2026-12-25')).toEqual([]);
	});

	it('carries a plan past 03.00', () => {
		const entries = collectEntries(
			calendar({ tasks: [task({ startTime: '02:00', endTime: '04:00' })] })
		);
		const on = (day: string) => hourSegments(entries, day).map(({ start, end }) => [start, end]);
		expect([on('2026-12-25'), on('2026-12-26')]).toEqual([[[1380, 1440]], [[0, 60]]]);
	});
});
