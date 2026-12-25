import { describe, expect, it } from 'vitest';
import {
	addDays,
	currentDay,
	dayPosition,
	daysBetween,
	formatClock,
	formatDay,
	formatNearDay,
	isDay
} from './dates';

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

describe('currentDay', () => {
	it.each([
		['2027-01-04T19:59:59Z', 'Asia/Jakarta', '2027-01-04'],
		['2027-01-04T20:00:00Z', 'Asia/Jakarta', '2027-01-05'],
		['2027-01-05T02:59:00Z', 'UTC', '2027-01-04']
	])('at %s in %s is %s', (moment, timeZone, expected) => {
		expect(currentDay(timeZone, new Date(moment))).toBe(expected);
	});
});

describe('dayPosition', () => {
	it.each([
		['2027-01-04T20:00:00Z', 0],
		['2027-01-05T02:00:00Z', 0.25],
		['2027-01-05T17:00:00Z', 0.875],
		['2027-01-05T19:59:00Z', 1439 / 1440]
	])('puts %s in Jakarta at %d', (moment, position) => {
		expect(dayPosition(new Date(moment), 'Asia/Jakarta')).toBe(position);
	});
});

it('writes the clock of the user', () => {
	expect(formatClock(new Date('2027-01-05T17:05:00Z'), 'Asia/Jakarta')).toBe('00.05');
});

it('names the year only for a day that is far away', () => {
	expect(formatNearDay('2027-01-01', '2026-12-25', 'id')).toBe('Jumat, 1 Januari');
	expect(formatNearDay('2028-01-01', '2026-12-25', 'id')).toBe('Sabtu, 1 Januari 2028');
	expect(daysBetween('2027-03-01', '2027-02-27')).toBe(-2);
});
