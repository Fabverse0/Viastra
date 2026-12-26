import { request, type ApiOptions } from './client';
import type { Mood } from './dailylog';

export type TimelineItem = {
	id: string;
	type:
		| 'task.completed'
		| 'milestone.completed'
		| 'goal.completed'
		| 'note.created'
		| 'achievement.created'
		| 'wishlist.fulfilled'
		| 'mood.recorded'
		| 'commits.recorded'
		| 'coding.recorded';
	source: 'app' | 'github' | 'wakatime';
	occurredAt: string;
	day: string;
	entityType:
		| 'task'
		| 'milestone'
		| 'goal'
		| 'note'
		| 'achievement'
		| 'wishlist_item'
		| 'daily_log'
		| 'github_repo'
		| 'coding_day';
	entityId: string;
	entityDate: string | null;
	/** The goal of a milestone event, null for every other one. */
	goalId: string | null;
	title?: string;
	mood?: Mood;
	/** Only for commits.recorded, whose title is the repository with its owner. */
	commits?: number;
	/** Only for coding.recorded, in full minutes. */
	seconds?: number;
	/** Only for coding.recorded: at most three, the longest first. */
	projects?: string[];
};

export type TimelinePage = { items: TimelineItem[]; nextCursor: string | null };
export type TimelineFilters = { from?: string; to?: string; limit?: number; cursor?: string };

export function listTimeline(query: TimelineFilters = {}, options?: ApiOptions) {
	return request<TimelinePage>('/timeline', { ...options, query });
}
