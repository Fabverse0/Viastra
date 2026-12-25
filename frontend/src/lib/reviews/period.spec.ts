import { describe, expect, it } from 'vitest';
import { isReviewKind, nearness, periodAt, periodTitle, readKind, stepPeriod } from './period';

describe('periodAt', () => {
	it.each([
		['weekly', '2026-12-21', '2026-12-21', '2026-12-27'],
		['weekly', '2026-12-27', '2026-12-21', '2026-12-27'],
		['weekly', '2027-01-01', '2026-12-28', '2027-01-03'],
		['monthly', '2026-12-31', '2026-12-01', '2026-12-31'],
		['monthly', '2028-02-29', '2028-02-01', '2028-02-29'],
		['yearly', '2026-07-14', '2026-01-01', '2026-12-31']
	] as const)('%s with %s', (kind, date, from, to) => {
		expect(periodAt(kind, date)).toEqual({ from, to });
	});
});

describe('stepPeriod', () => {
	it.each([
		['weekly', '2026-12-28', 1, '2027-01-04'],
		['weekly', '2027-01-04', -1, '2026-12-28'],
		['monthly', '2027-01-31', 1, '2027-02-01'],
		['monthly', '2027-01-15', -1, '2026-12-01'],
		['yearly', '2028-02-29', -1, '2027-01-01'],
		['yearly', '2026-12-31', 1, '2027-01-01']
	] as const)('%s from %s by %i', (kind, date, by, from) => {
		expect(stepPeriod(kind, date, by).from).toBe(from);
	});
});

describe('periodTitle', () => {
	const today = '2026-12-26';
	it.each([
		['weekly', '2026-12-21', '21 sampai 27 Desember', '21 to 27 December'],
		['weekly', '2026-09-28', '28 September sampai 4 Oktober', '28 September to 4 October'],
		[
			'weekly',
			'2026-12-28',
			'28 Desember 2026 sampai 3 Januari 2027',
			'28 December 2026 to 3 January 2027'
		],
		['weekly', '2025-03-10', '10 sampai 16 Maret 2025', '10 to 16 March 2025'],
		['monthly', '2026-12-05', 'Desember 2026', 'December 2026'],
		['yearly', '2026-12-05', '2026', '2026']
	] as const)('%s with %s', (kind, date, id, en) => {
		expect(periodTitle(kind, date, today, 'id')).toBe(id);
		expect(periodTitle(kind, date, today, 'en')).toBe(en);
	});
});

describe('nearness', () => {
	const today = '2027-01-01';
	it.each([
		['weekly', '2026-12-28', 'current'],
		['weekly', '2026-12-21', 'previous'],
		['weekly', '2026-12-14', 'past'],
		['weekly', '2027-01-04', 'future'],
		['monthly', '2026-12-31', 'previous'],
		['yearly', '2026-06-01', 'previous']
	] as const)('%s with %s is %s', (kind, date, expected) => {
		expect(nearness(kind, date, today)).toBe(expected);
	});
});

describe('the kind in the address', () => {
	it('knows the three kinds', () => {
		expect(isReviewKind('monthly')).toBe(true);
		expect(isReviewKind('daily')).toBe(false);
		expect(isReviewKind('toString')).toBe(false);
	});

	it('falls back to the week', () => {
		expect(readKind(new URLSearchParams('kind=yearly'))).toBe('yearly');
		expect(readKind(new URLSearchParams('kind=nope'))).toBe('weekly');
		expect(readKind(new URLSearchParams())).toBe('weekly');
	});
});
