import { describe, expect, it } from 'vitest';
import { clockAt, clockChange, minutesInto, openingMinute, placeBlocks, snap } from './hours';

describe('a time on a day from 03.00 to 03.00', () => {
	it.each([
		['03:00', 0],
		['08:30', 330],
		['23:45', 1245],
		['00:00', 1260],
		['02:59', 1439]
	])('%s is %i minutes into the day', (time, minutes) => {
		expect(minutesInto(time)).toBe(minutes);
		expect(clockAt(minutes)).toBe(time);
	});

	it('ends a day at 03:00 again', () => {
		expect(clockAt(1440)).toBe('03:00');
	});

	it('knows the clock on the days around it', () => {
		expect([clockAt(1500), clockAt(-240)]).toEqual(['04:00', '23:00']);
	});

	it('snaps to a quarter of an hour', () => {
		expect([snap(7), snap(8), snap(334)]).toEqual([0, 15, 330]);
	});
});

describe('blocks that overlap', () => {
	const place = (...times: [number, number][]) =>
		placeBlocks(times.map(([start, end]) => ({ start, end }))).map(({ column, columns }) => [
			column,
			columns
		]);

	it('gives a block alone the whole width', () => {
		expect(place([0, 60], [60, 120])).toEqual([
			[0, 1],
			[0, 1]
		]);
	});

	it('puts them side by side, and only those that touch', () => {
		expect(place([0, 90], [60, 120], [120, 180])).toEqual([
			[0, 2],
			[1, 2],
			[0, 1]
		]);
	});

	it('uses a column again that is free', () => {
		expect(place([0, 240], [0, 60], [60, 120], [90, 200])).toEqual([
			[0, 3],
			[1, 3],
			[1, 3],
			[2, 3]
		]);
	});

	it('keeps the order that was given, whatever starts first', () => {
		expect(place([60, 120], [0, 90])).toEqual([
			[1, 2],
			[0, 2]
		]);
	});

	it('counts a short block as high as it is drawn', () => {
		expect(place([0, 5], [10, 60])).toEqual([
			[0, 2],
			[1, 2]
		]);
	});
});

describe('the night that the clock changes', () => {
	it('is never there in Jakarta', () => {
		expect(clockChange('2027-03-27', 'Asia/Jakarta')).toBeUndefined();
	});

	it.each([
		// 02:00 becomes 03:00 in the night to Sunday, which still is Saturday here.
		['2027-03-27', 'Europe/Berlin', { hours: ['02:00'], skipped: true }],
		['2027-10-30', 'Europe/Berlin', { hours: ['02:00'], skipped: false }],
		['2027-03-13', 'America/New_York', { hours: ['02:00'], skipped: true }],
		['2027-11-06', 'America/New_York', { hours: ['01:00'], skipped: false }]
	])('%s in %s', (date, timeZone, change) => {
		expect(clockChange(date, timeZone)).toEqual(change);
	});

	it('leaves the days around it alone', () => {
		expect(clockChange('2027-03-26', 'Europe/Berlin')).toBeUndefined();
		expect(clockChange('2027-03-28', 'Europe/Berlin')).toBeUndefined();
	});
});

describe('where the hours open', () => {
	const visible = 16 * 60;
	it('starts just before the first block', () => {
		expect(openingMinute({ starts: [330, 180], visible })).toBe(150);
	});

	it('opens a day without hours in the morning', () => {
		expect(openingMinute({ starts: [], visible })).toBe(180);
	});

	it('keeps now on screen, with some room below it', () => {
		expect(openingMinute({ starts: [180], now: 200, visible })).toBe(150);
		expect(openingMinute({ starts: [180], now: 1200, visible })).toBe(360);
	});

	it('shows the present morning also when the first block is later', () => {
		expect(openingMinute({ starts: [900], now: 240, visible })).toBe(210);
	});

	it('never goes past either end', () => {
		expect(openingMinute({ starts: [0], visible })).toBe(0);
		expect(openingMinute({ starts: [1430], visible })).toBe(1440 - visible);
	});
});
