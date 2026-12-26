import { pathSegment, request, type ApiOptions } from './client';
import type { GoalStatus, ProgressType } from './goals';
import type { ConsistencySummary } from './tasks';

export type ReviewKind = 'weekly' | 'monthly' | 'yearly';

export type Review = {
	/** Null while nothing is stored for the period. */
	id: string | null;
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
	/** Wishes fulfilled in the period, listed like achievements. */
	fulfilledWishes: { count: number; items: { id: string; title: string; date: string }[] };
	/** Only on yearly reviews. */
	year?: ReviewYearSummary;
};

export type ReviewYearGoal = Omit<ReviewGoalSummary, 'status'> & {
	status: GoalStatus;
	areaId: string;
	areaName: string;
	startDate: string;
	endDate: string;
	completedAt: string | null;
};

export type ReviewYearGoals = {
	/** All unarchived goals. Items lists at most 200 of them, the earliest to start first. */
	count: number;
	statuses: Record<GoalStatus, number>;
	/** Archived goals are in neither count nor items. */
	archivedCount: number;
	items: ReviewYearGoal[];
};

export type ReviewMonthSummary = {
	periodStart: string;
	mood: ReviewSummary['mood'];
	tasksCompleted: number;
	achievementCount: number;
	fulfilledWishCount: number;
	consistency: ConsistencySummary;
};

export type ReviewYearSummary = {
	/** Goals whose period touches the year, with any status. */
	goals: ReviewYearGoals;
	/** Goals that start in the year after. */
	nextGoals: ReviewYearGoals;
	/** Only the months that have started. */
	months: ReviewMonthSummary[];
};

export type ReviewDetail = Review & { summary: ReviewSummary };
export type PatchReviewInput = { content?: string; nextFocus?: string; completed?: boolean };
export type ReviewFilters = { kind: ReviewKind; limit?: number; cursor?: string };
export type ReviewPage = { items: Review[]; nextCursor: string | null };
// periodStart is the current period, not the review the focus was written in.
export type ReviewFocus = { focus: string; periodStart: string };
export type CurrentReviewFocus = {
	week: ReviewFocus | null;
	month: ReviewFocus | null;
	year: ReviewFocus | null;
};

export function listReviews(query: ReviewFilters, options?: ApiOptions) {
	return request<ReviewPage>('/reviews', { ...options, query });
}

export async function getReview(kind: ReviewKind, date: string, options?: ApiOptions) {
	return request<ReviewDetail>(`/reviews/${pathSegment(kind)}/${pathSegment(date)}`, options);
}

export async function patchReview(
	kind: ReviewKind,
	date: string,
	/** The answer is `409 stale_edit` when another version is stored by now. Null for none yet. */
	body: PatchReviewInput & { expectedUpdatedAt?: string | null },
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
