import { describe, expect, it } from 'vitest';
import type { Goal } from '#lib/api/goals.js';
import type { LinkedGoal, Wish } from '#lib/api/manifesting.js';
import { groupWishes, isBare, nearestReward, promoteForm, rewardChoices, wishState } from './wish';

const link = (id: string, status: LinkedGoal['status'] = 'active'): LinkedGoal => ({
	id,
	title: `Goal ${id}`,
	status,
	archivedAt: null
});
const wish = (id: string, fields: Partial<Wish> = {}): Wish => ({
	id,
	title: `Wish ${id}`,
	description: '',
	url: null,
	estimatedPrice: null,
	rewardGoal: null,
	locked: false,
	promotedGoal: null,
	fulfilledAt: null,
	createdAt: '',
	updatedAt: '',
	archivedAt: null,
	...fields
});
const goal = (id: string, fields: Partial<Goal> = {}) =>
	({
		id,
		title: `Goal ${id}`,
		status: 'active',
		progress: 0,
		archivedAt: null,
		...fields
	}) as Goal;

const open = wish('open');
const locked = wish('locked', { rewardGoal: link('g1'), locked: true });
// Bought, and then its goal was opened again.
const bought = wish('bought', { rewardGoal: link('g1'), locked: true, fulfilledAt: '2026-12-01' });

describe('wishState', () => {
	it('says fulfilled first, also when the goal is open again', () => {
		expect(wishState(bought)).toBe('fulfilled');
		expect(wishState(locked)).toBe('locked');
		expect(wishState(open)).toBe('open');
	});

	it('groups in the order of the API', () => {
		const other = wish('other');
		expect(groupWishes([open, locked, other, bought])).toEqual({
			open: [open, other],
			locked: [locked],
			fulfilled: [bought]
		});
	});
});

describe('nearestReward', () => {
	const second = wish('second', { rewardGoal: link('g2'), locked: true });
	it('is the locked wish whose goal is furthest', () => {
		const goals = [goal('g1', { progress: 20 }), goal('g2', { progress: 60 })];
		expect(nearestReward([open, locked, second, bought], goals)).toEqual({
			wish: second,
			goal: goals[1]
		});
	});

	it('is nothing before there is progress, or when the goal was given up', () => {
		expect(nearestReward([locked], [goal('g1')])).toBeUndefined();
		expect(nearestReward([locked], [goal('g1', { progress: null })])).toBeUndefined();
		expect(nearestReward([locked], [])).toBeUndefined();
		const cancelled = goal('g1', { progress: 80, status: 'cancelled' });
		expect(nearestReward([locked], [cancelled])).toBeUndefined();
	});
});

describe('rewardChoices', () => {
	it('offers goals that can still be reached, and keeps the one that is linked', () => {
		const goals = [
			goal('g1'),
			goal('g2', { status: 'paused' }),
			goal('g3', { status: 'completed' }),
			goal('g4', { status: 'cancelled' })
		];
		expect(rewardChoices(goals, null).map(({ id }) => id)).toEqual(['g1', 'g2']);
		expect(rewardChoices(goals, link('g4', 'cancelled')).map(({ id }) => id)).toEqual([
			'g4',
			'g1',
			'g2'
		]);
		expect(rewardChoices(goals, link('g1')).map(({ id }) => id)).toEqual(['g1', 'g2']);
	});
});

describe('isBare', () => {
	it('is a wish that came from the Inbox with only a title', () => {
		expect(isBare(open)).toBe(true);
		expect(isBare(wish('a', { description: 'Warna biru' }))).toBe(false);
		expect(isBare(wish('a', { estimatedPrice: 5 }))).toBe(false);
		expect(isBare(locked)).toBe(false);
	});
});

describe('promoteForm', () => {
	it('uses the price as the amount to reach', () => {
		const jepang = wish('w', { title: 'Jepang', description: 'Musim semi', estimatedPrice: 25e6 });
		expect(promoteForm(jepang, '2026-12-26')).toEqual({
			areaId: '',
			title: 'Jepang',
			description: 'Musim semi',
			startDate: '2026-12-26',
			endDate: '',
			progressType: 'target',
			targetValue: '25.000.000',
			unit: ''
		});
	});

	it('does not measure an amount without a price', () => {
		expect(promoteForm(open, '2026-12-26')).toMatchObject({
			progressType: 'auto',
			targetValue: ''
		});
	});
});
