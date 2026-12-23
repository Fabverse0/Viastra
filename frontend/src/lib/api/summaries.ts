import { request, type ApiOptions } from './client';
import type { Affirmation } from './manifesting';
import type { ReviewSummary } from './reviews';
import type { OccurrenceStatus } from './tasks';

/** Plain text in the user's language, as it would be sent. */
export type Summary<T> = {
	/** There is nothing to report, so a sender may skip it. */
	empty: boolean;
	title: string;
	body: string;
	/** One or two sentences, for a notification. */
	short: string;
	data: T;
};

export type SummaryTask = {
	id: string;
	title: string;
	status: OccurrenceStatus;
	/** Null for a recurring task or one without a date. */
	dueDate: string | null;
};

export type MorningSummary = Summary<{
	date: string;
	focus: SummaryTask[];
	/** Still open that day, without the focus. */
	tasks: SummaryTask[];
	overdue: SummaryTask[];
	/** Active goals that end within two weeks, the closest first. */
	goals: { id: string; title: string; endDate: string; progress: number | null }[];
	inboxPending: number;
	affirmation: Affirmation | null;
}>;

/** Covers the last finished week. */
export type WeeklySummary = Summary<{
	periodStart: string;
	periodEnd: string;
	reviewCompleted: boolean;
	summary: ReviewSummary;
}>;

export function getMorningSummary(options?: ApiOptions) {
	return request<MorningSummary>('/summaries/morning', options);
}

export function getWeeklySummary(options?: ApiOptions) {
	return request<WeeklySummary>('/summaries/weekly', options);
}
