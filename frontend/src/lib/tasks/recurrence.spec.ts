import { describe, expect, it } from 'vitest';
import { buildRule, parseRule, type Repeat } from './recurrence';

const weekly: Repeat = { frequency: 'WEEKLY', interval: 1, weekdays: ['MO', 'TH'], until: '' };

describe('buildRule', () => {
	it('leaves out what is the default', () => {
		expect(buildRule({ frequency: 'DAILY', interval: 1, weekdays: [], until: '' })).toBe(
			'FREQ=DAILY'
		);
	});

	it('writes the weekdays from Monday on, whatever the order they were chosen in', () => {
		expect(buildRule({ ...weekly, weekdays: ['SU', 'TH', 'MO'] })).toBe(
			'FREQ=WEEKLY;BYDAY=MO,TH,SU'
		);
	});

	it('writes the interval and the last day', () => {
		expect(buildRule({ ...weekly, interval: 2, until: '2027-03-01' })).toBe(
			'FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;UNTIL=20270301'
		);
	});

	it('ignores weekdays that were chosen before the frequency changed', () => {
		expect(buildRule({ ...weekly, frequency: 'MONTHLY' })).toBe('FREQ=MONTHLY');
	});
});

describe('parseRule', () => {
	it.each([
		'FREQ=DAILY',
		'FREQ=DAILY;INTERVAL=3',
		'FREQ=WEEKLY',
		'FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;UNTIL=20270301',
		'FREQ=MONTHLY',
		'FREQ=YEARLY;UNTIL=20301231'
	])('reads %s back unchanged', (rule) => {
		const repeat = parseRule(rule);
		expect(repeat && buildRule(repeat)).toBe(rule);
	});

	it('does not depend on the order of the parts', () => {
		expect(parseRule('BYDAY=MO,TH;FREQ=WEEKLY')).toEqual(weekly);
	});

	it.each([
		'FREQ=DAILY;COUNT=5',
		'FREQ=MONTHLY;BYDAY=2MO',
		'FREQ=MONTHLY;BYMONTHDAY=-1',
		'FREQ=YEARLY;BYMONTH=6',
		'FREQ=DAILY;BYDAY=MO',
		'FREQ=WEEKLY;BYDAY=1MO',
		'FREQ=HOURLY',
		'FREQ=DAILY;INTERVAL=0',
		'FREQ=DAILY;UNTIL=2027',
		''
	])('refuses %s, which the form cannot show', (rule) => {
		expect(parseRule(rule)).toBeNull();
	});
});
