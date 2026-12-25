import { describe, expect, it } from 'vitest';
import type { Goal, Milestone } from '#lib/api/goals.js';
import { byAttention, daysUntil, forecast, planStatus, ringSegments, timePassed } from './status';

// 100 days, so that one day is one percent.
const goal = {
	id: 'g',
	status: 'active',
	startDate: '2027-01-01',
	endDate: '2027-04-10',
	progressType: 'manual',
	progress: 50,
	currentValue: null,
	targetValue: null,
	archivedAt: null
} as Goal;
const after = (days: number) => new Date(Date.UTC(2027, 0, 1 + days)).toISOString().slice(0, 10);

describe('timePassed', () => {
	it('counts the days that are over', () => {
		expect(timePassed(goal, after(0))).toBe(0);
		expect(timePassed(goal, after(55))).toBe(55);
		expect(timePassed(goal, after(100))).toBe(100);
	});

	it('stays between 0 and 100', () => {
		expect(timePassed(goal, after(-9))).toBe(0);
		expect(timePassed(goal, after(400))).toBe(100);
	});

	it('works for a goal of one day', () => {
		expect(timePassed({ ...goal, endDate: goal.startDate }, after(0))).toBe(0);
		expect(timePassed({ ...goal, endDate: goal.startDate }, after(1))).toBe(100);
	});
});

describe('planStatus', () => {
	it('is behind only from more than 10 points', () => {
		expect(planStatus(goal, after(60))).toBe('on_track');
		expect(planStatus(goal, after(61))).toBe('behind');
	});

	it('is behind once the end date has passed, but not on the last day itself', () => {
		expect(planStatus({ ...goal, progress: 95 }, after(99))).toBe('on_track');
		expect(planStatus({ ...goal, progress: 95 }, after(100))).toBe('behind');
	});

	it('is not behind when everything is done and only the user has to say so', () => {
		expect(planStatus({ ...goal, progress: 100 }, after(120))).toBe('on_track');
	});

	it('says nothing about a goal that is not running', () => {
		expect(planStatus(goal, after(-1))).toBeUndefined();
		expect(planStatus({ ...goal, status: 'paused' }, after(90))).toBeUndefined();
		expect(planStatus({ ...goal, archivedAt: '2027-01-02T00:00:00Z' }, after(90))).toBeUndefined();
	});

	it('does not claim to be on track without anything to measure', () => {
		expect(planStatus({ ...goal, progress: null }, after(5))).toBeUndefined();
		expect(planStatus({ ...goal, progress: null }, after(100))).toBe('behind');
	});
});

describe('forecast', () => {
	const run: Goal = { ...goal, progressType: 'target', targetValue: 500, currentValue: 100 };

	it('continues at the average per day so far and rounds up', () => {
		// 100 in 10 days, so 400 take 40 more.
		expect(forecast(run, after(9))).toBe(after(49));
		// 30 in 9 days, so 470 take 141.
		expect(forecast({ ...run, currentValue: 30 }, after(8))).toBe(after(149));
		expect(forecast({ ...run, currentValue: 30, targetValue: 500.01 }, after(8))).toBe(after(150));
	});

	it('is not thrown off by decimals', () => {
		expect(forecast({ ...run, currentValue: 0.3, targetValue: 0.9 }, after(9))).toBe(after(29));
	});

	it('needs a week, a record, a target and something left', () => {
		expect(forecast(run, after(6))).toBeUndefined();
		expect(forecast(run, after(7))).toBeDefined();
		expect(forecast({ ...run, currentValue: 0 }, after(20))).toBeUndefined();
		expect(forecast({ ...run, currentValue: 500 }, after(20))).toBeUndefined();
		expect(forecast(goal, after(20))).toBeUndefined();
		expect(forecast({ ...run, status: 'paused' }, after(20))).toBeUndefined();
	});

	it('gives no date that is a lifetime away', () => {
		expect(forecast({ ...run, targetValue: 999999999999.99 }, after(20))).toBeUndefined();
	});
});

describe('byAttention', () => {
	const today = after(60);
	const order = (...goals: Partial<Goal>[]) =>
		byAttention(
			goals.map((one, index) => ({ ...goal, id: String(index), ...one })),
			today
		).map(({ id }) => id);

	it('starts with what is furthest behind', () => {
		expect(order({ progress: 55 }, { progress: 10 }, { progress: 40 })).toEqual(['1', '2', '0']);
	});

	it('puts a goal whose end has passed before one that is only behind', () => {
		expect(order({ progress: 0 }, { progress: 90, endDate: '2027-02-01' })).toEqual(['1', '0']);
	});

	it('puts a goal without anything to measure after those that say how far they are', () => {
		expect(order({ progress: null }, { progress: 90 }, { startDate: '2027-04-01' })).toEqual([
			'1',
			'0',
			'2'
		]);
		expect(order({ progress: 10 }, { progress: null, endDate: '2027-02-01' })).toEqual(['1', '0']);
	});

	it('takes the nearest end when nothing else differs, and what did not start last', () => {
		expect(
			order({ startDate: '2027-04-01' }, { progress: 60 }, { progress: 60, endDate: '2027-04-09' })
		).toEqual(['2', '1', '0']);
	});
});

describe('ringSegments', () => {
	const milestone = (completedAt: string | null, archivedAt: string | null = null) =>
		({ completedAt, archivedAt }) as Milestone;

	it('leaves out the archive and marks the first open milestone', () => {
		const done = milestone('2027-01-02T00:00:00Z');
		const segments = ringSegments([done, milestone(null, 'x'), milestone(null), milestone(null)]);
		expect(segments).toEqual([
			{ done: true, progress: 0 },
			{ done: false, progress: 100 },
			{ done: false, progress: 0 }
		]);
	});
});

it('counts days across a change of year', () => {
	expect(daysUntil('2027-01-01', '2026-12-25')).toBe(7);
	expect(daysUntil('2026-12-24', '2026-12-25')).toBe(-1);
});
