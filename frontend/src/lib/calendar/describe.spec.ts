import { describe, expect, it } from 'vitest';
import type { CalendarEventItem, CalendarTask, Deadline } from '#lib/api/calendar.js';
import { describeEntry, entryLabel, whenText } from './describe';
import { collectEntries } from './entries';

const today = '2026-12-26';
const read = (part: {
	event?: Partial<CalendarEventItem>;
	task?: Partial<CalendarTask>;
	deadline?: Partial<Deadline>;
}) =>
	collectEntries({
		from: '',
		to: '',
		events: part.event
			? [
					{
						id: 'e',
						title: 'Kuliah',
						areaId: null,
						allDay: false,
						startDate: today,
						startTime: '08:00',
						endDate: today,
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
						id: 't',
						title: 'Lari',
						areaId: null,
						milestoneId: null,
						status: 'open',
						date: today,
						startTime: null,
						endTime: null,
						startsAt: null,
						endsAt: null,
						occurrenceDate: today,
						moved: false,
						...part.task
					}
				]
			: [],
		deadlines: part.deadline
			? [{ type: 'goal', id: 'g', title: 'Lulus', date: today, ...part.deadline } as Deadline]
			: []
	})[0];

describe('the words below a title', () => {
	it.each([
		[{ event: {} }, today, ['08.00 sampai 09.40']],
		[
			{ event: { endDate: '2026-12-27', endTime: '05:00' } },
			today,
			['Sejak Sabtu, 26 Desember, 08.00', 'Sampai Minggu, 27 Desember, 05.00']
		],
		[{ event: { allDay: true, startTime: null, endTime: null } }, today, ['Seharian']],
		[
			{ event: { allDay: true, startTime: null, endTime: null, endDate: '2026-12-28' } },
			today,
			['Seharian', 'Sampai Senin, 28 Desember']
		],
		[
			{ event: { occurrenceDate: '2026-12-25', moved: true } },
			today,
			['08.00 sampai 09.40', 'Dipindah dari Jumat, 25 Desember']
		],
		// Only its hours were changed.
		[{ event: { occurrenceDate: today, moved: true } }, today, ['08.00 sampai 09.40']],
		[{ task: {} }, today, []],
		[{ task: { status: 'skipped' } }, today, ['Dilewati']],
		[
			{ task: { occurrenceDate: '2026-12-25', moved: true } },
			today,
			['Dipindah dari Jumat, 25 Desember']
		],
		[{ deadline: {} }, today, ['Tanggal akhir goal']],
		[{ deadline: { type: 'milestone' } }, today, ['Tenggat milestone']],
		[{ deadline: { type: 'task' } }, today, ['Tenggat']]
	] as const)('%j', (part, day, words) => {
		expect(describeEntry(read(part as Parameters<typeof read>[0]), day)).toEqual(words);
	});

	it('says that a plan is on the day it is due', () => {
		const [entry] = collectEntries({
			from: '',
			to: '',
			events: [],
			tasks: [
				{
					id: 't',
					title: 'Lari',
					date: today,
					startTime: '10:00',
					endTime: '11:00',
					status: 'open',
					occurrenceDate: null
				} as CalendarTask
			],
			deadlines: [{ type: 'task', id: 't', date: today } as Deadline]
		});
		expect(describeEntry(entry, today)).toEqual(['10.00 sampai 11.00', 'Tenggatnya hari ini juga']);
	});
});

it('reads everything out for a screen reader', () => {
	expect(entryLabel(read({ event: {} }), today, 'Kuliah')).toBe(
		'Kuliah, kegiatan, Sabtu, 26 Desember, 08.00 sampai 09.40, Kuliah'
	);
	expect(entryLabel(read({ task: { status: 'done' } }), today)).toBe(
		'Lari, tugas, Sabtu, 26 Desember, selesai'
	);
	expect(entryLabel(read({ deadline: {} }), today)).toBe(
		'Lulus, tanggal akhir goal, Sabtu, 26 Desember'
	);
});

it('says when something is', () => {
	expect(whenText({ date: '2026-12-28', start: 300 }, today)).toBe('Senin, 28 Desember, 08.00');
	expect(whenText({ date: '2026-12-28', start: null }, today)).toBe('Senin, 28 Desember');
	expect(whenText({ date: '2026-12-27', start: 1500 }, today)).toBe('Senin, 28 Desember, 04.00');
});
