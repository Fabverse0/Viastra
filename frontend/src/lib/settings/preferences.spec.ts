import { describe, it, expect } from 'vitest';
import {
	moveArea,
	timeZones,
	deliveryWarning,
	schedule,
	schedulePatch,
	areaPatch,
	searchZones
} from './preferences';

describe('area order', () => {
	it('moves to an exact position in either direction without changing the source', () => {
		const ids = ['first', 'second', 'last'];
		expect(moveArea(ids, 'first', 2)).toEqual(['second', 'last', 'first']);
		expect(moveArea(ids, 'last', 0)).toEqual(['last', 'first', 'second']);
		expect(ids).toEqual(['first', 'second', 'last']);
	});
	it('skips a missing row, a no-op and either edge', () => {
		const ids = ['a', 'b'];
		for (const [id, target] of [
			['missing', 1],
			['a', 0],
			['a', -1],
			['b', 2]
		] as const)
			expect(moveArea(ids, id, target)).toBeUndefined();
	});
	it('does not overwrite unrelated area fields', () => {
		const area = { name: 'A', color: 'pink', icon: 'wallet' } as const;
		expect(areaPatch(area, { ...area, name: ' B ' })).toEqual({ name: 'B' });
	});
});
it('offers the browser zone first, preserves valid saved aliases and excludes special names', () => {
	expect(
		timeZones('Asia/Jakarta', 'US/Eastern', [
			'Factory',
			'Asia/Jakarta',
			'right/UTC',
			'localtime',
			'posixrules',
			'posix/Africa/Cairo',
			'Europe/Paris'
		])
	).toEqual(['Asia/Jakarta', 'US/Eastern', 'Europe/Paris', 'UTC']);
	expect(timeZones('Factory', 'UTC', [])).toEqual(['UTC']);
});
it('finds a zone by city or region, however it is typed', () => {
	const zones = ['Asia/Jakarta', 'America/New_York', 'Europe/Paris'];
	expect(searchZones(zones, ' new york ')).toEqual(['America/New_York']);
	expect(searchZones(zones, 'ASIA/')).toEqual(['Asia/Jakarta']);
	expect(searchZones(zones, '  ')).toEqual([]);
});
const quiet = { start: '22:00', end: '06:00' };
describe('delivery warnings', () => {
	it('includes the quiet start but excludes its end', () => {
		expect(deliveryWarning('22:00', quiet)).toBe('quiet');
		expect(deliveryWarning('00:00', quiet)).toBe('quiet');
		expect(deliveryWarning('06:00', quiet)).toBeUndefined();
		expect(deliveryWarning('12:00', { start: '11:30', end: '14:00' })).toBe('quiet');
	});
	it('warns only below half an hour before quiet or day change', () => {
		expect(deliveryWarning('21:31', quiet)).toBe('short');
		expect(deliveryWarning('21:30', quiet)).toBeUndefined();
		expect(deliveryWarning('02:31', null)).toBe('short');
		expect(deliveryWarning('03:00', null)).toBeUndefined();
		expect(deliveryWarning('23:55', { start: '00:10', end: '01:00' })).toBe('short');
	});
});
it('patches only changed reminder fields, including explicit off values', () => {
	const original = {
		checkInTime: '21:00',
		quietHours: quiet,
		morningSummaryTime: '06:30',
		telegramEnabled: true,
		webPushEnabled: true
	};
	const form = schedule(original);
	expect(schedulePatch(original, form)).toEqual({});
	expect(schedulePatch(original, { ...form, quiet: false, morning: false })).toEqual({
		quietHours: null,
		morningSummaryTime: null
	});
	expect(schedulePatch(original, { ...form, end: '06:15' })).toEqual({
		quietHours: { start: '22:00', end: '06:15' }
	});
});
