import { describe, expect, it } from 'vitest';
import { planForm, planOf, withPlanStart } from './plan-form';

describe('the form of a plan', () => {
	it('proposes an hour when there is no plan', () => {
		expect(planForm({ date: '2026-12-26', start: 300 })).toEqual({
			date: '2026-12-26',
			hasHours: true,
			startTime: '08:00',
			endTime: '09:00'
		});
	});

	it('sends hours only when they are wanted', () => {
		const form = planForm({ date: '2026-12-26', start: 300 });
		expect(planOf(form)).toEqual({ date: '2026-12-26', startTime: '08:00', endTime: '09:00' });
		expect(planOf({ ...form, hasHours: false })).toEqual({ date: '2026-12-26' });
	});

	it('moves the end with the start, also past midnight', () => {
		const form = planForm({ date: '2026-12-26', start: 300 });
		expect(withPlanStart(form, '23:30')).toEqual({ startTime: '23:30', endTime: '00:30' });
		expect(withPlanStart(form, '')).toEqual({ startTime: '', endTime: '09:00' });
		expect(withPlanStart({ ...form, startTime: '' }, '10:00')).toEqual({
			startTime: '10:00',
			endTime: '09:00'
		});
	});
});
