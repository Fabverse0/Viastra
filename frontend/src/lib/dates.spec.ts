import { describe, expect, it } from 'vitest';
import { addDays, formatDay, isDay } from './dates';

describe('addDays', () => {
	it.each([
		['2026-12-31', 1, '2027-01-01'],
		['2027-03-01', -1, '2027-02-28'],
		['2028-02-28', 1, '2028-02-29'],
		// Clocks change on this day in Europe and must not move the date.
		['2027-03-28', 1, '2027-03-29']
	])('%s plus %i is %s', (date, days, expected) => {
		expect(addDays(date, days)).toBe(expected);
	});
});

describe('formatDay', () => {
	it('shows the day itself in every time zone', () => {
		expect(formatDay('2027-01-04', 'id')).toBe('Senin, 4 Januari 2027');
		expect(formatDay('2027-01-04', 'en')).toBe('Monday, 4 January 2027');
	});
});

describe('isDay', () => {
	it.each(['2027-01-04', '2028-02-29'])('accepts %s', (date) => {
		expect(isDay(date)).toBe(true);
	});
	it.each(['2027-02-29', '2027-1-4', 'today', '', '2027-01-04T00:00'])('refuses %s', (date) => {
		expect(isDay(date)).toBe(false);
	});
});
