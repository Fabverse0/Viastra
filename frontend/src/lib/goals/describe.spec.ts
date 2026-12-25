import { describe, expect, it } from 'vitest';
import type { Goal } from '#lib/api/goals.js';
import { m } from '#lib/paraglide/messages.js';
import { describeAmount, describeProgress } from './describe';

const goal = {
	progress: 24,
	currentValue: 120.5,
	targetValue: 500,
	unit: 'km'
} as Goal;

describe('describeProgress', () => {
	it('names the amount only for a goal with a target', () => {
		expect(describeProgress(goal)).toBe('24% tercapai, 120,5 dari 500 km');
		expect(describeProgress({ ...goal, currentValue: null, targetValue: null })).toBe(
			'24% tercapai'
		);
	});

	it('says that there is nothing to compute yet, which is not the same as 0%', () => {
		expect(describeProgress({ ...goal, progress: null })).toBe(m.goal_no_progress());
		expect(describeProgress({ ...goal, progress: 0, currentValue: 0 })).toBe(
			'0% tercapai, 0 dari 500 km'
		);
	});
});

it('leaves out a unit that is not there', () => {
	expect(describeAmount(12.5, '')).toBe('12,5');
});
