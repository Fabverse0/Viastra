import { beforeEach, describe, expect, it, vi } from 'vitest';
import * as calendarApi from '#lib/api/calendar.js';
import type { CalendarEventItem, CalendarTask, Deadline } from '#lib/api/calendar.js';
import * as tasksApi from '#lib/api/tasks.js';
import type { Task } from '#lib/api/tasks.js';
import { collectEntries, type Entry } from './entries';
import { accepts, moveEntry, moveTask, resized } from './moves';

const getEvent = vi.spyOn(calendarApi, 'getEvent');
const patchEvent = vi.spyOn(calendarApi, 'patchEvent').mockResolvedValue({} as never);
const patchEventOccurrence = vi
	.spyOn(calendarApi, 'patchEventOccurrence')
	.mockResolvedValue({} as never);
const patchTask = vi.spyOn(tasksApi, 'patchTask').mockResolvedValue({} as never);
const getTask = vi.spyOn(tasksApi, 'getTask');
const planOccurrence = vi.spyOn(tasksApi, 'planOccurrence').mockResolvedValue({} as never);
beforeEach(() => vi.clearAllMocks());

const entry = (part: {
	event?: Partial<CalendarEventItem>;
	task?: Partial<CalendarTask>;
	deadline?: Partial<Deadline>;
}): Entry =>
	collectEntries({
		from: '',
		to: '',
		events: part.event
			? [
					{
						id: 'e1',
						title: 'Kuliah',
						areaId: null,
						allDay: false,
						startDate: '2026-12-25',
						startTime: '08:00',
						endDate: '2026-12-25',
						endTime: '09:40',
						occurrenceDate: null,
						moved: false,
						...part.event
					} as CalendarEventItem
				]
			: [],
		tasks: part.task
			? [
					{
						id: 't1',
						title: 'Lari',
						areaId: null,
						milestoneId: null,
						status: 'open',
						date: '2026-12-25',
						startTime: '15:00',
						endTime: '17:00',
						startsAt: '',
						endsAt: '',
						occurrenceDate: null,
						moved: false,
						...part.task
					}
				]
			: [],
		deadlines: part.deadline
			? [
					{
						type: 'task',
						id: 't1',
						title: 'Lari',
						date: '2026-12-25',
						...part.deadline
					} as Deadline
				]
			: []
	})[0];
const whole = { startTime: null, endTime: null } as const;

describe('moving an event', () => {
	it('keeps its length and can be put back', async () => {
		const { save, undo, single } = moveEntry(entry({ event: {} }), {
			date: '2026-12-26',
			start: 1380
		});
		await save();
		expect(patchEvent).toHaveBeenLastCalledWith('e1', {
			startDate: '2026-12-26',
			startTime: '02:00',
			endDate: '2026-12-27',
			endTime: '03:40'
		});
		await undo();
		expect(patchEvent).toHaveBeenLastCalledWith('e1', {
			startDate: '2026-12-25',
			startTime: '08:00',
			endDate: '2026-12-25',
			endTime: '09:40'
		});
		expect(single).toBe(false);
	});

	it('keeps its hours on another day of the month', async () => {
		await moveEntry(entry({ event: {} }), { date: '2026-12-30' }).save();
		expect(patchEvent).toHaveBeenLastCalledWith(
			'e1',
			expect.objectContaining({ startDate: '2026-12-30', startTime: '08:00' })
		);
	});

	it('moves all of its days when it lasts whole days', async () => {
		const trip = entry({
			event: { allDay: true, endDate: '2026-12-27', ...whole }
		});
		await moveEntry(trip, { date: '2026-12-31', start: null }).save();
		expect(patchEvent).toHaveBeenLastCalledWith('e1', {
			startDate: '2026-12-31',
			endDate: '2027-01-02'
		});
	});

	it('only moves one occurrence of a repeating event', async () => {
		const usual = moveEntry(entry({ event: { occurrenceDate: '2026-12-25' } }), {
			date: '2026-12-26',
			start: 300
		});
		await usual.save();
		expect(patchEventOccurrence).toHaveBeenLastCalledWith('e1', '2026-12-25', {
			move: expect.objectContaining({ startDate: '2026-12-26', endTime: '09:40' }) as unknown
		});
		expect(usual.single).toBe(true);
		await usual.undo();
		expect(patchEventOccurrence).toHaveBeenLastCalledWith('e1', '2026-12-25', { move: null });
		expect(patchEvent).not.toHaveBeenCalled();
	});

	it('goes back to where it was moved before', async () => {
		const move = {
			startDate: '2027-03-13',
			startTime: '02:30',
			endDate: '2027-03-14',
			endTime: '04:30'
		};
		const occurrenceDate = '2027-03-12';
		getEvent.mockResolvedValueOnce({
			changes: [{ occurrenceDate, cancelled: false, move }]
		} as calendarApi.CalendarEvent);
		const moved = entry({
			event: {
				occurrenceDate,
				moved: true,
				startDate: '2027-03-14',
				startTime: '03:30',
				endDate: '2027-03-14',
				endTime: '04:30'
			}
		});
		const change = moveEntry(moved, { date: '2027-03-15', start: 300 });
		await change.save();
		await change.undo();
		expect(patchEventOccurrence).toHaveBeenLastCalledWith('e1', occurrenceDate, { move });
	});
});

describe('moving a task', () => {
	it('changes the plan and never the due date', async () => {
		const { save, undo } = moveEntry(entry({ task: {} }), { date: '2026-12-26', start: 1200 });
		await save();
		expect(patchTask).toHaveBeenLastCalledWith('t1', {
			plan: { date: '2026-12-26', startTime: '23:00', endTime: '01:00' }
		});
		await undo();
		expect(patchTask).toHaveBeenLastCalledWith('t1', {
			plan: { date: '2026-12-25', startTime: '15:00', endTime: '17:00' }
		});
	});

	it('can start on the day before the one that it was dropped on', async () => {
		await moveEntry(entry({ task: {} }), { date: '2026-12-26', start: -60 }).save();
		expect(patchTask).toHaveBeenLastCalledWith('t1', {
			plan: { date: '2026-12-25', startTime: '02:00', endTime: '04:00' }
		});
	});

	it('gives a due task a plan of an hour, and takes it away again', async () => {
		getTask.mockResolvedValue({ id: 't1', plan: null } as Task);
		const { save, undo } = moveEntry(entry({ deadline: {} }), { date: '2026-12-24', start: 300 });
		await save();
		expect(patchTask).toHaveBeenLastCalledWith('t1', {
			plan: { date: '2026-12-24', startTime: '08:00', endTime: '09:00' }
		});
		await undo();
		expect(patchTask).toHaveBeenLastCalledWith('t1', { plan: null });
	});

	it('remembers the plan of a due task that is on another day', async () => {
		const plan = { date: '2027-03-01', startTime: '10:00', endTime: '10:30' };
		getTask.mockResolvedValue({ id: 't1', plan } as Task);
		const { save, undo } = moveEntry(entry({ deadline: {} }), { date: '2026-12-24', start: 300 });
		await save();
		await undo();
		expect(patchTask).toHaveBeenLastCalledWith('t1', { plan });
	});

	it('only moves one occurrence, with or without hours', async () => {
		const usual = entry({ task: { occurrenceDate: '2026-12-25', ...whole } });
		const { save, undo } = moveEntry(usual, { date: '2026-12-26', start: null });
		await save();
		expect(planOccurrence).toHaveBeenLastCalledWith('t1', '2026-12-25', { date: '2026-12-26' });
		await undo();
		expect(planOccurrence).toHaveBeenLastCalledWith('t1', '2026-12-25', null);

		const planned = entry({ task: { occurrenceDate: '2026-12-24', moved: true } });
		await moveEntry(planned, { date: '2026-12-26', start: null }).undo();
		expect(planOccurrence).toHaveBeenLastCalledWith('t1', '2026-12-24', {
			date: '2026-12-25',
			startTime: '15:00',
			endTime: '17:00'
		});
	});

	it('puts an old plan back that was already over', async () => {
		const plan = { date: '2026-12-20', startTime: '10:00', endTime: '10:30' };
		const { save, undo } = moveTask({ id: 't1', plan }, { date: '2026-12-26', start: 300 });
		await save();
		expect(patchTask).toHaveBeenLastCalledWith('t1', {
			plan: { date: '2026-12-26', startTime: '08:00', endTime: '08:30' }
		});
		await undo();
		expect(patchTask).toHaveBeenLastCalledWith('t1', { plan });
	});
});

describe('another end', () => {
	it('stays at least a quarter of an hour after the start', () => {
		const lecture = entry({ event: {} });
		expect(resized(lecture, '2026-12-25', 420)).toBe(420);
		expect(resized(lecture, '2026-12-25', 100)).toBe(315);
	});

	it('counts from the first day', () => {
		const night = entry({
			event: { startTime: '23:00', endDate: '2026-12-26', endTime: '05:00' }
		});
		expect(resized(night, '2026-12-26', 60)).toBe(1500);
	});

	it('is less than a day for a plan', () => {
		const run = entry({ task: { startTime: '02:00', endTime: '04:00' } });
		expect(resized(run, '2026-12-26', 1430)).toBe(1380 + 1425);
	});

	it('is saved without moving the start', async () => {
		await moveEntry(entry({ event: {} }), { date: '2026-12-25', start: 300, end: 420 }).save();
		expect(patchEvent).toHaveBeenLastCalledWith(
			'e1',
			expect.objectContaining({ startTime: '08:00', endTime: '10:00' })
		);
	});
});

describe('what can be dropped where', () => {
	it.each([
		['an event with hours', { event: {} }, [true, false, true]],
		['an event of whole days', { event: { allDay: true, ...whole } }, [false, true, true]],
		['a planned task', { task: {} }, [true, false, true]],
		['an occurrence', { task: { occurrenceDate: '2026-12-25', ...whole } }, [true, true, true]],
		['a skipped occurrence', { task: { status: 'skipped' } }, [false, false, false]],
		['a due task', { deadline: {} }, [true, false, false]],
		['a goal', { deadline: { type: 'goal' } }, [false, false, false]]
	] as const)('%s', (_name, part, [hours, whole, month]) => {
		const it = entry(part);
		expect([accepts(it, 'hours'), accepts(it, 'whole'), accepts(it, 'month')]).toEqual([
			hours,
			whole,
			month
		]);
	});
});
