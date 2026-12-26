import { expect, it } from 'vitest';
import type { Goal } from '#lib/api/goals.js';
import type { Wish } from '#lib/api/manifesting.js';
import { describeWish, goalName, siteOf } from './describe';

const wish = {
	description: '',
	url: null,
	estimatedPrice: 1250000,
	rewardGoal: { id: 'g1', title: 'Lari', status: 'active', archivedAt: null },
	locked: true,
	promotedGoal: null,
	fulfilledAt: null
} as Wish;
const zone = 'Asia/Jakarta';

it('says in words what a wish waits for', () => {
	expect(describeWish(wish, { progress: 24 } as Goal, zone)).toBe(
		'Terkunci sampai Lari tercapai · 24% tercapai · Sekitar 1.250.000'
	);
	// The goal of a reward can be in the archive, and is not in the list then.
	expect(describeWish(wish, undefined, zone)).toBe(
		'Terkunci sampai Lari tercapai · Sekitar 1.250.000'
	);
});

it('names what is still missing', () => {
	const bare = { ...wish, estimatedPrice: null, rewardGoal: null, locked: false };
	expect(describeWish(bare, undefined, zone)).toBe('Terbuka · Belum ada rincian');
});

it('counts the night as the day before', () => {
	const bought = { ...wish, fulfilledAt: '2026-12-11T18:30:00Z' };
	expect(describeWish(bought, undefined, zone)).toMatch(/^Terwujud 11 Des 2026 · /);
});

it('says what became of a goal that cannot be chosen any more', () => {
	const goal = { title: 'Lari', status: 'active', archivedAt: null } as const;
	expect(goalName(goal)).toBe('Lari');
	expect(goalName({ ...goal, status: 'cancelled' })).toBe('Lari (Dibatalkan)');
	expect(goalName({ ...goal, archivedAt: '2026-12-01' })).toBe('Lari (Arsip)');
});

it('names the site of a link', () => {
	expect(siteOf('https://www.toko.example/a?b=1')).toBe('toko.example');
});
