import { describe, expect, it } from 'vitest';
import type { ReviewSummary, ReviewYearGoal } from '#lib/api/reviews.js';
import { isQuiet, moodOf, reachedLists, yearGoalsByArea } from './summary';

const empty: ReviewSummary = {
	areas: [],
	activity: {
		tasksCompleted: 0,
		milestonesCompleted: 0,
		goalsCompleted: 0,
		notesCreated: 0,
		completedGoals: [],
		completedMilestones: []
	},
	mood: { average: null, daysRecorded: 0 },
	consistency: { done: 0, scheduled: 0, percent: null },
	achievements: { count: 0, items: [] },
	fulfilledWishes: { count: 0, items: [] }
};
const dated = (id: string, title: string) => ({ id, title, date: '2026-12-24' });

describe('moodOf', () => {
	it.each([
		[1, 1],
		[2.4, 2],
		[2.5, 3],
		[4.6, 5]
	])('%d is closest to mood %i', (average, value) => {
		expect(moodOf(average)?.value).toBe(value);
	});

	it('has no word without a recorded mood', () => {
		expect(moodOf(null)).toBeUndefined();
	});
});

describe('isQuiet', () => {
	it('is true when nothing was recorded', () => {
		expect(isQuiet(empty)).toBe(true);
	});

	it('counts repeating tasks that were scheduled and not done', () => {
		const consistency = { done: 0, scheduled: 3, percent: 0 };
		expect(isQuiet({ ...empty, consistency })).toBe(false);
	});

	it.each([
		{ mood: { average: 3, daysRecorded: 1 } },
		{ achievements: { count: 1, items: [dated('a', 'Juara')] } },
		{ activity: { ...empty.activity, tasksCompleted: 1 } }
	])('is false with %o', (part) => {
		expect(isQuiet({ ...empty, ...part })).toBe(false);
	});
});

describe('reachedLists', () => {
	it('does not name a goal again that already is an achievement', () => {
		const lists = reachedLists({
			...empty,
			activity: {
				...empty.activity,
				goalsCompleted: 2,
				completedGoals: [
					{ id: 'g1', title: 'Lari 500 km' },
					{ id: 'g2', title: 'Baca 12 buku' }
				]
			},
			achievements: { count: 1, items: [dated('a1', 'Lari 500 km')] }
		});
		expect(lists.achievements).toEqual({ items: [dated('a1', 'Lari 500 km')], more: 0 });
		expect(lists.goals).toEqual({ items: [{ id: 'g2', title: 'Baca 12 buku' }], more: 0 });
	});

	it('hides one goal for each achievement with its name', () => {
		const lists = reachedLists({
			...empty,
			activity: {
				...empty.activity,
				goalsCompleted: 2,
				completedGoals: [
					{ id: 'g1', title: 'Baca buku' },
					{ id: 'g2', title: 'Baca buku' }
				]
			},
			achievements: { count: 1, items: [dated('a1', 'Baca buku')] }
		});
		expect(lists.goals.items).toHaveLength(1);
	});

	it('says how many are not in the list', () => {
		const items = Array.from({ length: 20 }, (_, index) => dated(`w${index}`, `W${index}`));
		const lists = reachedLists({ ...empty, fulfilledWishes: { count: 23, items } });
		expect(lists.wishes.more).toBe(3);
	});
});

it('groups the goals of a year by area, in the order in which they appear', () => {
	const goal = (id: string, areaId: string) =>
		({ id, areaId, areaName: areaId.toUpperCase() }) as ReviewYearGoal;
	const [a, b, c] = [goal('1', 'x'), goal('2', 'y'), goal('3', 'x')];
	expect(yearGoalsByArea([a, b, c])).toEqual([
		{ id: 'x', name: 'X', goals: [a, c] },
		{ id: 'y', name: 'Y', goals: [b] }
	]);
});
