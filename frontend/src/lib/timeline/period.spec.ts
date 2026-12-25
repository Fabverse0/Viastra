import { describe, expect, it } from 'vitest';
import { monthOf, periodOf, readRange, rangeSearch, shiftMonth, stampDays, weekOf } from './period';

const friday = '2026-12-25';

describe('ranges', () => {
	it.each([
		['2026-12-21', '2026-12-21', '2026-12-27'],
		[friday, '2026-12-21', '2026-12-27'],
		['2026-12-27', '2026-12-21', '2026-12-27'],
		['2027-01-01', '2026-12-28', '2027-01-03']
	])('the week of %s starts on Monday', (day, from, to) => {
		expect(weekOf(day)).toEqual({ from, to });
	});

	it.each([
		['2027-02', '2027-02-01', '2027-02-28'],
		['2028-02', '2028-02-01', '2028-02-29'],
		['2026-12', '2026-12-01', '2026-12-31']
	])('the month %s', (month, from, to) => {
		expect(monthOf(month)).toEqual({ from, to });
	});

	it('steps over the turn of the year', () => {
		expect(shiftMonth('2027-01', -1)).toBe('2026-12');
		expect(shiftMonth('2026-12', 1)).toBe('2027-01');
	});
});

describe('address', () => {
	it('keeps only real dates', () => {
		const params = new URLSearchParams('from=2026-02-30&to=2026-12-25');
		expect(readRange(params)).toEqual({ from: '', to: friday });
		expect(rangeSearch({ from: '', to: friday })).toBe('?to=2026-12-25');
		expect(rangeSearch({ from: '', to: '' })).toBe('');
	});

	it('names the period that the dates stand for today', () => {
		expect(periodOf({ from: '', to: '' }, friday)).toBe('all');
		expect(periodOf(weekOf(friday), friday)).toBe('week');
		expect(periodOf(monthOf('2026-12'), friday)).toBe('month');
		expect(periodOf(weekOf('2026-12-18'), friday)).toBe('custom');
		expect(periodOf({ from: friday, to: friday }, friday)).toBe('custom');
	});
});

it('stamps only the days on which every focus was done', () => {
	const days = [
		{ date: '2026-12-01', total: 3, done: 3 },
		{ date: '2026-12-02', total: 3, done: 2 },
		{ date: '2026-12-03', total: 1, done: 1 }
	];
	expect(stampDays(days)).toEqual(['2026-12-01', '2026-12-03']);
});
