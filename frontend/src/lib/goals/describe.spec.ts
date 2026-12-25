import { describe, expect, it } from 'vitest';
import type { Goal } from '#lib/api/goals.js';
import { m } from '#lib/paraglide/messages.js';
import { describeAmount, describeProgress, planReason } from './describe';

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

describe('planReason', () => {
	const running = {
		...goal,
		status: 'active',
		progressType: 'auto',
		startDate: '2027-01-01',
		endDate: '2027-12-31',
		lastProgressAt: '2027-02-01T05:00:00Z',
		archivedAt: null
	} as Goal;
	const reason = (one: Goal, today: string) => planReason(one, today, 'Asia/Jakarta');

	it('says what the status is based on', () => {
		expect(reason(running, '2027-02-19')).toBe('18 hari belum ada kemajuan.');
		expect(reason(running, '2027-02-02')).toBe('Progres 24%, waktunya sudah lewat 8%.');
		expect(reason(running, '2028-01-01')).toBe('Tanggal akhirnya sudah lewat.');
		expect(reason(running, '2026-12-31')).toBe('Mulai 1 Jan 2027.');
	});

	it('is silent when there is nothing to explain', () => {
		expect(reason({ ...running, progress: null }, '2027-02-02')).toBeUndefined();
		expect(reason({ ...running, status: 'paused' }, '2027-02-02')).toBeUndefined();
	});
});
