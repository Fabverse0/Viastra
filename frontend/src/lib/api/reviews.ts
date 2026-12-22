import { pathSegment, request, type ApiOptions } from './client';
import type { GoalStatus, ProgressType } from './goals';
import type { ConsistencySummary } from './tasks';

export type ReviewKind = 'weekly' | 'monthly';

export type Review = {
	kind: ReviewKind;
	periodStart: string;
	periodEnd: string;
	content: string;
	nextFocus: string;
	completedAt: string | null;
	updatedAt: string | null;
};

export type ReviewGoalSummary = {
	id: string;
	title: string;
	status: Extract<GoalStatus, 'active' | 'paused'>;
	progressType: ProgressType;
	/** Current progress at read time, including on reviews for past periods. */
	progress: number | null;
};

type CompletedItem = { id: string; title: string };

export type ReviewSummary = {
	areas: { id: string; name: string; goals: ReviewGoalSummary[] }[];
	activity: {
		tasksCompleted: number;
		milestonesCompleted: number;
		goalsCompleted: number;
		notesCreated: number;
		completedGoals: CompletedItem[];
		completedMilestones: CompletedItem[];
	};
	mood: { average: number | null; daysRecorded: number };
	/** Covers the period up to today while it is still running. */
	consistency: ConsistencySummary;
	/** Counts all of them, but lists at most 20, the latest first. */
	achievements: { count: number; items: { id: string; title: string; date: string }[] };
};

export type ReviewDetail = Review & { summary: ReviewSummary };
export type PatchReviewInput = { content?: string; nextFocus?: string; completed?: boolean };
export type ReviewFilters = { kind: ReviewKind; limit?: number; cursor?: string };
export type ReviewPage = { items: Review[]; nextCursor: string | null };
// periodStart is the current period, not the review the focus was written in.
export type ReviewFocus = { focus: string; periodStart: string };
export type CurrentReviewFocus = { week: ReviewFocus | null; month: ReviewFocus | null };

export function listReviews(query: ReviewFilters, options?: ApiOptions) {
	return request<ReviewPage>('/reviews', { ...options, query });
}

export async function getReview(kind: ReviewKind, date: string, options?: ApiOptions) {
	return request<ReviewDetail>(`/reviews/${pathSegment(kind)}/${pathSegment(date)}`, options);
}

export async function patchReview(
	kind: ReviewKind,
	date: string,
	body: PatchReviewInput,
	options?: ApiOptions
) {
	return request<ReviewDetail>(`/reviews/${pathSegment(kind)}/${pathSegment(date)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

export function getReviewFocus(options?: ApiOptions) {
	return request<CurrentReviewFocus>('/reviews/focus', options);
}
