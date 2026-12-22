import { expect, it, vi } from 'vitest';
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
		achievements: { count: 1, items: [{ id: 'example', title: 'Won', date: '2026-12-20' }] }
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

it('patches only the fields supplied, including explicit clears', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(detail));
	const patch = { nextFocus: '', completed: false };
	await expect(patchReview('monthly', '2026-12-20', patch, { fetchFn })).resolves.toEqual(detail);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/monthly/2026-12-20',
		expect.objectContaining({
			method: 'PATCH',
			headers: { 'Content-Type': 'application/json' },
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

it('gets focus for both current periods', async () => {
	const focus: CurrentReviewFocus = {
		week: { focus: 'Read', periodStart: '2026-12-21' },
		month: null
	};
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(focus));
	await expect(getReviewFocus({ fetchFn })).resolves.toEqual(focus);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/reviews/focus',
		expect.objectContaining({ method: 'GET' })
	);
});
