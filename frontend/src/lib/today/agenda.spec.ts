import { describe, expect, it } from 'vitest';
import type { Calendar, CalendarEventItem, CalendarTask } from '#lib/api/calendar.js';
import { agendaOf, fitting } from './agenda';

const date = '2027-01-04';
const next = '2027-01-05';

/** In Jakarta. Hours before 03:00 belong to the day before. */
const instant = (day: string, time: string) => {
	const at = Date.parse(`${day}T${time}:00+07:00`) + (time < '03:00' ? 86_400_000 : 0);
	return new Date(at).toISOString();
};

const event = (
	id: string,
	[startDate, startTime]: [string, string],
	[endDate, endTime]: [string, string],
	changes: Partial<CalendarEventItem> = {}
) =>
	({
		id,
		title: id,
		areaId: null,
		occurrenceDate: null,
		moved: false,
		allDay: false,
		startDate,
		startTime,
		endDate,
		endTime,
		startsAt: instant(startDate, startTime),
		endsAt: instant(endDate, endTime),
		...changes
	}) as CalendarEventItem;

const wholeDay = (id: string, startDate: string, endDate: string) =>
	({
		...event(id, [startDate, '08:00'], [endDate, '09:00']),
		allDay: true,
		startTime: null,
		endTime: null,
		startsAt: null,
		endsAt: null
	}) as CalendarEventItem;

const task = (
	id: string,
	hours: [string, string] | null,
	changes: Partial<CalendarTask> = {}
): CalendarTask => ({
	id,
	title: id,
	areaId: null,
	milestoneId: null,
	status: 'open',
	date,
	startTime: hours && hours[0],
	endTime: hours && hours[1],
	startsAt: hours && instant(date, hours[0]),
	endsAt: hours && instant(date, hours[1]),
	occurrenceDate: null,
	moved: false,
	...changes
});

const calendar = (events: CalendarEventItem[], tasks: CalendarTask[] = []): Calendar => ({
	from: date,
	to: date,
	events,
	tasks,
	deadlines: []
});
const rows = (events: CalendarEventItem[], tasks: CalendarTask[] = []) =>
	agendaOf(calendar(events, tasks), date).map(({ id, start, details }) => [id, start, ...details]);

describe('agendaOf', () => {
	it('puts events and planned tasks in the order of the day, which ends at 03.00', () => {
		expect(
			rows(
				[
					wholeDay('holiday', date, date),
					event('class', [date, '09:00'], [date, '10:30']),
					event('train', [date, '01:00'], [date, '02:00'])
				],
				[task('write', ['19:00', '20:00'])]
			)
		).toEqual([
			['holiday', 'Seharian'],
			['class', '09.00', 'sampai 10.30'],
			['write', '19.00', 'sampai 20.00'],
			['train', '01.00', 'sampai 02.00']
		]);
	});

	it('leaves out tasks without hours and skipped ones', () => {
		const skipped = task('skipped', ['07:00', '08:00'], { status: 'skipped' });
		expect(rows([], [task('list', null), skipped])).toEqual([]);
	});

	it('says that something started on an earlier day', () => {
		expect(
			rows(
				[event('shift', ['2027-01-03', '22:00'], [date, '06:00'])],
				[task('night', ['02:00', '04:00'], { date: '2027-01-03' })]
			)
		).toEqual([
			['shift', 'Lanjutan', 'sampai 06.00'],
			['night', 'Lanjutan', 'sampai 04.00']
		]);
	});

	it('names the day on which it ends when that is a later one', () => {
		expect(
			rows([
				wholeDay('trip', date, '2027-01-06'),
				event('camp', [date, '08:00'], ['2027-01-06', '12:00'])
			])
		).toEqual([
			['trip', 'Seharian', 'sampai Rabu, 6 Januari'],
			['camp', '08.00', 'sampai Rabu, 6 Januari 12.00']
		]);
	});

	it('does not call 03.00, the end of the day, another day', () => {
		expect(rows([event('party', [date, '22:00'], [next, '03:00'])])).toEqual([
			['party', '22.00', 'sampai 03.00']
		]);
	});

	it('says from which day something was moved', () => {
		const moved = { occurrenceDate: '2027-01-01', moved: true };
		const later = { occurrenceDate: date, moved: true };
		expect(
			rows([
				event('gym', [date, '07:00'], [date, '08:00'], moved),
				event('lunch', [date, '13:00'], [date, '14:00'], later)
			])
		).toEqual([
			['gym', '07.00', 'sampai 08.00', 'Dipindah dari Jumat, 1 Januari'],
			['lunch', '13.00', 'sampai 14.00']
		]);
	});

	it('gives two occurrences of one event on a day keys of their own', () => {
		const own = event('class', [date, '09:00'], [date, '10:00'], { occurrenceDate: date });
		const moved = event('class', [date, '13:00'], [date, '14:00'], {
			occurrenceDate: '2027-01-01',
			moved: true
		});
		const keys = agendaOf(calendar([own, moved]), date).map(({ key }) => key);
		expect(new Set(keys).size).toBe(2);
	});
});

describe('fitting', () => {
	const entries = agendaOf(
		calendar([
			wholeDay('holiday', date, date),
			event('a', [date, '07:00'], [date, '08:00']),
			event('b', [date, '09:00'], [date, '10:00']),
			event('c', [date, '19:00'], [date, '20:00'])
		]),
		date
	);
	const ids = (limit: number, time: string) =>
		fitting(entries, limit, new Date(instant(date, time))).map(({ id }) => id);

	it('shows everything that fits, also what is over', () => {
		expect(ids(4, '21:00')).toEqual(['holiday', 'a', 'b', 'c']);
	});

	it('first drops what ended the longest ago', () => {
		expect(ids(3, '12:00')).toEqual(['holiday', 'b', 'c']);
		expect(ids(2, '12:00')).toEqual(['holiday', 'c']);
	});

	it('drops the last ones when nothing is over yet', () => {
		expect(ids(2, '06:00')).toEqual(['holiday', 'a']);
	});
});
