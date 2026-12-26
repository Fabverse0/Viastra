import { describe, expect, it } from 'vitest';
import { monthDays, step, viewDays, viewTitle, weekDays } from './range';

describe('the days of a view', () => {
	it('starts a week on Monday', () => {
		const week = weekDays('2026-12-27');
		expect([week[0], week[6], week.length]).toEqual(['2026-12-21', '2026-12-27', 7]);
		expect(weekDays('2026-12-28')[0]).toBe('2026-12-28');
	});

	it.each([
		['2026-12-26', '2026-11-30', '2027-01-10'],
		// Starts on a Monday and fits in four weeks.
		['2027-02-14', '2027-02-01', '2027-03-14'],
		['2028-02-29', '2028-01-31', '2028-03-12']
	])('gives the month of %s 42 days', (date, first, last) => {
		const days = monthDays(date);
		expect([days.length, days[0], days[41]]).toEqual([42, first, last]);
	});

	it('has the week of every day inside the days of its month', () => {
		for (const date of ['2026-12-01', '2026-12-31', '2027-02-28', '2027-05-31', '2027-08-01']) {
			expect(monthDays(date)).toEqual(expect.arrayContaining(weekDays(date)));
		}
	});

	it('shows one day, a week or a month', () => {
		expect(viewDays('day', '2026-12-26')).toEqual(['2026-12-26']);
		expect(viewDays('week', '2026-12-26')).toHaveLength(7);
		expect(viewDays('month', '2026-12-26')).toHaveLength(42);
	});
});

describe('going on and back', () => {
	it.each([
		['day', '2026-12-31', 1, '2027-01-01'],
		['week', '2026-12-31', -1, '2026-12-24'],
		['agenda', '2026-12-31', 1, '2027-01-07'],
		['month', '2026-12-15', 1, '2027-01-15'],
		// The day that a shorter month does not have.
		['month', '2027-01-31', 1, '2027-02-28'],
		['month', '2027-03-31', -1, '2027-02-28']
	] as const)('%s of %s by %i is %s', (view, date, by, next) => {
		expect(step(view, date, by)).toBe(next);
	});

	it('stays within the dates that the backend knows', () => {
		expect(step('month', '2099-12-20', 1)).toBe('2099-12-31');
		expect(step('week', '2000-01-02', -1)).toBe('2000-01-01');
	});
});

describe('the title', () => {
	const today = '2026-12-26';
	it.each([
		['week', '2026-12-26', '21 sampai 27 Desember'],
		['week', '2026-12-30', '28 Desember sampai 3 Januari'],
		['week', '2028-06-07', '5 sampai 11 Juni 2028'],
		['week', '2028-12-28', '25 sampai 31 Desember 2028'],
		['week', '2029-12-31', '31 Desember 2029 sampai 6 Januari 2030'],
		['day', '2026-12-25', 'Jumat, 25 Desember'],
		['day', '2028-12-25', 'Senin, 25 Desember 2028'],
		['month', '2026-12-25', 'Desember 2026'],
		['agenda', '2026-12-26', 'Mulai 26 Desember'],
		['agenda', '2028-12-26', 'Mulai 26 Desember 2028']
	] as const)('of the %s of %s is %s', (view, date, title) => {
		expect(viewTitle(view, date, today, 'id')).toBe(title);
	});

	it('is there in English', () => {
		expect(viewTitle('week', '2026-12-26', today, 'en')).toBe('21 to 27 December');
		expect(viewTitle('month', '2026-12-26', today, 'en')).toBe('December 2026');
	});
});
