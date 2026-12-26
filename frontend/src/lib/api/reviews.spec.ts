import { expect, it, vi } from 'vitest';
import { clientId } from './client';
import {
	getReview,
	getReviewFocus,
	listReviews,
	patchReview,
	type CurrentReviewFocus,
	type Review,
	type ReviewDetail,
	type ReviewPage
} from './reviews';

const saved: Review = {
	id: 'review',
	kind: 'monthly',
	periodStart: '2026-12-01',
	periodEnd: '2026-12-31',
	content: '',
	nextFocus: '',
	completedAt: null,
	updatedAt: '2026-12-22T05:00:00Z'
};

const detail: ReviewDetail = {
	...saved,
	summary: {
		areas: [],
		activity: {
			tasksCompleted: 1,
			milestonesCompleted: 0,
			goalsCompleted: 0,
			notesCreated: 0,
			completedGoals: [],
			completedMilestones: []
		},
		mood: { average: null, daysRecorded: 0 },
		consistency: { done: 5, scheduled: 6, percent: 83 },
		achievements: { count: 1, items: [{ id: 'example', title: 'Won', date: '2026-12-20' }] },
		fulfilledWishes: {
			count: 1,
			items: [{ id: 'wish', title: 'Keyboard', date: '2026-12-19' }]
		}
	}
};

it('gets a review by kind and encoded calendar date', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(detail));
	const date = '2026-12-20/?example';
	await expect(getReview('monthly', date, { fetchFn })).resolves.toEqual(detail);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/monthly/2026-12-20%2F%3Fexample',
		expect.objectContaining({ method: 'GET' })
	);
});

it('gets a yearly review with its goals and months', async () => {
	const goals = {
		count: 1,
		statuses: { active: 0, paused: 0, completed: 1, cancelled: 0 },
		archivedCount: 0,
		items: [
			{
				id: 'goal',
				title: 'Run',
				status: 'completed' as const,
				progressType: 'manual' as const,
				progress: 100,
				areaId: 'area',
				areaName: 'Health',
				startDate: '2026-01-01',
				endDate: '2026-12-31',
				completedAt: '2026-12-20T05:00:00Z'
			}
		]
	};
	const yearly: ReviewDetail = {
		...detail,
		kind: 'yearly',
		periodStart: '2026-01-01',
		summary: {
			...detail.summary,
			year: {
				goals,
				nextGoals: { ...goals, count: 0, items: [] },
				months: [
					{
						periodStart: '2026-01-01',
						mood: { average: 4, daysRecorded: 2 },
						tasksCompleted: 3,
						achievementCount: 1,
						fulfilledWishCount: 1,
						consistency: { done: 0, scheduled: 0, percent: null }
					}
				]
			}
		}
	};
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(yearly));
	await expect(getReview('yearly', '2026-12-31', { fetchFn })).resolves.toEqual(yearly);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/yearly/2026-12-31',
		expect.objectContaining({ method: 'GET' })
	);
});

it('patches only the fields supplied, including explicit clears', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(detail));
	const patch = { nextFocus: '', completed: false, expectedUpdatedAt: null };
	await expect(patchReview('monthly', '2026-12-20', patch, { fetchFn })).resolves.toEqual(detail);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/monthly/2026-12-20',
		expect.objectContaining({
			method: 'PATCH',
			headers: { 'Content-Type': 'application/json', 'X-Client-Id': clientId },
			body: JSON.stringify(patch)
		})
	);
});

it('lists saved reviews with kind and cursor filters', async () => {
	const page: ReviewPage = { items: [saved], nextCursor: 'next' };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(page));
	await expect(
		listReviews({ kind: 'monthly', limit: 2, cursor: 'previous+' }, { fetchFn })
	).resolves.toEqual(page);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews?kind=monthly&limit=2&cursor=previous%2B',
		expect.objectContaining({ method: 'GET' })
	);
});

it('gets focus for all current periods', async () => {
	const focus: CurrentReviewFocus = {
		week: { focus: 'Read', periodStart: '2026-12-21' },
		month: null,
		year: { focus: 'Health', periodStart: '2026-01-01' }
	};
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(focus));
	await expect(getReviewFocus({ fetchFn })).resolves.toEqual(focus);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/focus',
		expect.objectContaining({ method: 'GET' })
	);
});
