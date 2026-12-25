import { describe, expect, it } from 'vitest';
import type { Goal, Milestone } from '#lib/api/goals.js';
import {
	byAttention as sort,
	daysIdle as idle,
	forecast,
	planStatus as status,
	ringSegments,
	timePassed
} from './status';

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
	lastProgressAt: null,
	archivedAt: null
} as Goal;
const after = (days: number) => new Date(Date.UTC(2027, 0, 1 + days)).toISOString().slice(0, 10);

const zone = 'Asia/Jakarta';
const planStatus = (one: Goal, today: string) => status(one, today, zone);
const daysIdle = (one: Goal, today: string) => idle(one, today, zone);
/** Noon in Jakarta. */
const at = (days: number) => `${after(days)}T05:00:00Z`;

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

describe('daysIdle', () => {
	it('counts days of the user, which start at 03:00', () => {
		const late = { ...goal, lastProgressAt: `${after(9)}T19:30:00Z` };
		// 02:30 in Jakarta still belongs to the day before.
		expect(daysIdle(late, after(10))).toBe(1);
		expect(daysIdle({ ...goal, lastProgressAt: `${after(9)}T20:30:00Z` }, after(10))).toBe(0);
	});

	it('counts from the start without progress, and never from before the start', () => {
		expect(daysIdle(goal, after(5))).toBe(5);
		expect(daysIdle({ ...goal, lastProgressAt: at(-30) }, after(5))).toBe(5);
	});
});

describe('planStatus without progress for a while', () => {
	const moving: Goal = { ...goal, progressType: 'auto', progress: 50 };

	it('needs a look from 14 days', () => {
		expect(planStatus({ ...moving, lastProgressAt: at(20) }, after(33))).toBe('on_track');
		expect(planStatus({ ...moving, lastProgressAt: at(20) }, after(34))).toBe('attention');
		expect(planStatus(moving, after(14))).toBe('attention');
	});

	it('is not said about a goal that is behind, done, or without anything to measure', () => {
		expect(planStatus({ ...moving, lastProgressAt: at(20) }, after(80))).toBe('behind');
		expect(planStatus({ ...moving, progress: 100 }, after(40))).toBe('on_track');
		expect(planStatus({ ...moving, progress: null }, after(40))).toBeUndefined();
	});

	it('is not said about a percentage set by hand, because those changes are not counted', () => {
		expect(planStatus({ ...moving, progressType: 'manual' }, after(40))).toBe('on_track');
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
		sort(
			goals.map((one, index) => ({ ...goal, id: String(index), ...one })),
			today,
			zone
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

	it('puts what is behind before what stands still, and that before what is on track', () => {
		const auto = { progressType: 'auto', progress: 60 } as const;
		expect(
			order(
				{ ...auto, progress: 51, lastProgressAt: at(59) },
				{ ...auto, lastProgressAt: at(40) },
				{ ...auto, lastProgressAt: at(20) },
				{ ...auto, progress: 45, lastProgressAt: at(59) }
			)
		).toEqual(['3', '2', '1', '0']);
	});

	it('takes the nearest end when nothing else differs, and what did not start last', () => {
		expect(
			order({ startDate: '2027-04-01' }, { progress: 60 }, { progress: 60, endDate: '2027-04-09' })
		).toEqual(['2', '1', '0']);
	});
});

describe('ringSegments', () => {
	const milestone = (progress: number, archivedAt: string | null = null) =>
		({ progress, completedAt: progress === 100 ? 'x' : null, archivedAt }) as Milestone;

	it('leaves out the archive and says how far each milestone is', () => {
		expect(ringSegments([milestone(100), milestone(30, 'x'), milestone(40), milestone(0)])).toEqual(
			[
				{ done: true, progress: 100 },
				{ done: false, progress: 40 },
				{ done: false, progress: 0 }
			]
		);
	});
});
