import { describe, expect, it, vi } from 'vitest';
import type { ApiOptions } from './client';
import {
	createAffirmation,
	createVisionItem,
	createWish,
	getAffirmation,
	getTodaysAffirmation,
	getVisionItem,
	getWish,
	listAffirmations,
	listVisionItems,
	listWishlist,
	patchAffirmation,
	patchVisionItem,
	patchWish,
	promoteWish,
	reorderVisionItems,
	type Affirmation,
	type VisionItem,
	type Wish
} from './manifesting';

const times = {
	createdAt: '2027-03-04T05:00:00Z',
	updatedAt: '2027-03-04T05:00:00Z',
	archivedAt: null
};
const affirmation: Affirmation = { id: 'example', content: 'I keep going', ...times };
const visionItem: VisionItem = {
	id: 'example',
	title: 'House',
	description: '**Near** the sea',
	areaId: null,
	imageUrl: 'https://example.com/house.jpg',
	position: 1,
	...times
};
const wish: Wish = {
	id: 'example',
	title: 'Watch',
	description: '',
	url: null,
	estimatedPrice: 1500.5,
	rewardGoal: { id: 'goal', title: 'Run', status: 'active', archivedAt: null },
	locked: true,
	promotedGoal: null,
	fulfilledAt: null,
	...times
};
const goalDates = { startDate: '2027-01-01', endDate: '2027-12-31' };

type Case = [
	name: string,
	call: (options: ApiOptions) => Promise<unknown>,
	method: string,
	url: string,
	result: unknown,
	body?: object
];

describe('manifesting', () => {
	it.each<Case>([
		[
			'lists affirmations',
			(options) => listAffirmations({ archived: false }, options),
			'GET',
			'/api/affirmations?archived=false',
			{ affirmations: [affirmation] }
		],
		[
			'gets the affirmation of the day',
			(options) => getTodaysAffirmation(options),
			'GET',
			'/api/affirmations/today',
			{ date: '2027-03-04', affirmation: null }
		],
		[
			'gets an affirmation by its encoded id',
			(options) => getAffirmation('a/b?c', options),
			'GET',
			'/api/affirmations/a%2Fb%3Fc',
			affirmation
		],
		[
			'creates an affirmation',
			(options) => createAffirmation({ content: 'I keep going' }, options),
			'POST',
			'/api/affirmations',
			affirmation,
			{ content: 'I keep going' }
		],
		[
			'archives an affirmation',
			(options) => patchAffirmation('a/b', { archived: true }, options),
			'PATCH',
			'/api/affirmations/a%2Fb',
			affirmation,
			{ archived: true }
		],
		[
			'lists vision items',
			(options) => listVisionItems({ areaId: 'area', archived: true }, options),
			'GET',
			'/api/vision-items?areaId=area&archived=true',
			{ items: [visionItem] }
		],
		[
			'gets a vision item',
			(options) => getVisionItem('a/b', options),
			'GET',
			'/api/vision-items/a%2Fb',
			visionItem
		],
		[
			'creates a vision item',
			(options) => createVisionItem({ title: 'House', areaId: 'area' }, options),
			'POST',
			'/api/vision-items',
			visionItem,
			{ title: 'House', areaId: 'area' }
		],
		[
			'clears fields of a vision item',
			(options) => patchVisionItem('a/b', { areaId: null, imageUrl: null }, options),
			'PATCH',
			'/api/vision-items/a%2Fb',
			visionItem,
			{ areaId: null, imageUrl: null }
		],
		[
			'lists the wishlist',
			(options) => listWishlist({ fulfilled: false }, options),
			'GET',
			'/api/wishlist?fulfilled=false',
			{ items: [wish] }
		],
		['gets a wish', (options) => getWish('a/b', options), 'GET', '/api/wishlist/a%2Fb', wish],
		[
			'creates a wish',
			(options) =>
				createWish({ title: 'Watch', estimatedPrice: 1500.5, rewardGoalId: 'goal' }, options),
			'POST',
			'/api/wishlist',
			wish,
			{ title: 'Watch', estimatedPrice: 1500.5, rewardGoalId: 'goal' }
		],
		[
			'unlinks the goal and fulfils a wish at once',
			(options) => patchWish('a/b', { rewardGoalId: null, fulfilled: true }, options),
			'PATCH',
			'/api/wishlist/a%2Fb',
			wish,
			{ rewardGoalId: null, fulfilled: true }
		],
		[
			'promotes a wish without repeating its price',
			(options) =>
				promoteWish('a/b', { areaId: 'area', ...goalDates, progressType: 'target' }, options),
			'POST',
			'/api/wishlist/a%2Fb/promote',
			wish,
			{ areaId: 'area', ...goalDates, progressType: 'target' }
		]
	])('%s', async (_name, call, method, url, result, body) => {
		const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(result));
		await expect(call({ fetchFn })).resolves.toEqual(result);
		expect(fetchFn).toHaveBeenCalledWith(
			url,
			expect.objectContaining({ method, body: body && JSON.stringify(body) })
		);
	});

	it('reorders the vision board', async () => {
		const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
		await expect(reorderVisionItems(['b', 'a'], { fetchFn })).resolves.toBeUndefined();
		expect(fetchFn).toHaveBeenCalledWith(
			'/api/vision-items/order',
			expect.objectContaining({ method: 'PUT', body: JSON.stringify({ ids: ['b', 'a'] }) })
		);
	});

	it('reports a locked reward with its code', async () => {
		const fetchFn = vi
			.fn<typeof fetch>()
			.mockResolvedValue(Response.json({ error: 'reward_locked' }, { status: 409 }));
		await expect(patchWish('example', { fulfilled: true }, { fetchFn })).rejects.toMatchObject({
			kind: 'http',
			status: 409,
			code: 'reward_locked'
		});
	});
});
