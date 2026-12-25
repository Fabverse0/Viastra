import { describe, expect, it } from 'vitest';
import { buildRule, nextDate, parseRule, type Repeat } from './recurrence';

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

describe('nextDate', () => {
	const every = (fields: Partial<Repeat>): Repeat => ({ ...weekly, weekdays: [], ...fields });

	// 4 January 2027 is a Monday. The backend counts weeks from Monday.
	it.each([
		['today itself', every({ frequency: 'DAILY' }), '2027-01-04', '2027-02-01', '2027-02-01'],
		[
			'every 3 days',
			every({ frequency: 'DAILY', interval: 3 }),
			'2027-01-04',
			'2027-01-08',
			'2027-01-10'
		],
		['the weekday of the start', every({}), '2027-01-04', '2027-02-03', '2027-02-08'],
		['the chosen weekdays', every({ weekdays: ['TH'] }), '2027-01-04', '2027-02-03', '2027-02-04'],
		[
			'the same alternate weeks',
			every({ interval: 2, weekdays: ['MO'] }),
			'2027-01-07',
			'2027-01-08',
			'2027-01-18'
		],
		[
			'the day of the month',
			every({ frequency: 'MONTHLY' }),
			'2027-01-15',
			'2027-02-16',
			'2027-03-15'
		],
		[
			'a month that has the day',
			every({ frequency: 'MONTHLY' }),
			'2027-01-31',
			'2027-02-01',
			'2027-03-31'
		],
		[
			'the same alternate months',
			every({ frequency: 'MONTHLY', interval: 2 }),
			'2027-01-15',
			'2027-02-01',
			'2027-03-15'
		],
		[
			'the day of the year',
			every({ frequency: 'YEARLY' }),
			'2027-01-15',
			'2027-02-01',
			'2028-01-15'
		],
		['a leap year', every({ frequency: 'YEARLY' }), '2028-02-29', '2028-03-01', '2032-02-29'],
		['the start when that is later', every({}), '2027-03-01', '2027-02-01', '2027-03-01']
	])('finds %s', (_, repeat, start, from, expected) => {
		expect(nextDate(repeat, start, from)).toBe(expected);
	});

	it('ignores the last day, so that a rule can be ended', () => {
		const ended = every({ frequency: 'DAILY', until: '2027-01-10' });
		expect(nextDate(ended, '2027-01-04', '2027-02-01')).toBe('2027-02-01');
	});

	it('gives up on a date that cannot be stored', () => {
		const rare = every({ frequency: 'YEARLY', interval: 90 });
		expect(nextDate(rare, '2027-01-04', '2027-02-01')).toBeUndefined();
	});
});
