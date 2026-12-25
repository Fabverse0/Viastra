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
		| 'mood.recorded';
	source: 'app';
	occurredAt: string;
	day: string;
	entityType:
		'task' | 'milestone' | 'goal' | 'note' | 'achievement' | 'wishlist_item' | 'daily_log';
	entityId: string;
	entityDate: string | null;
	/** The goal of a milestone event, null for every other one. */
	goalId: string | null;
	title?: string;
	mood?: Mood;
};

export type TimelinePage = { items: TimelineItem[]; nextCursor: string | null };
export type TimelineFilters = { from?: string; to?: string; limit?: number; cursor?: string };

export function listTimeline(query: TimelineFilters = {}, options?: ApiOptions) {
	return request<TimelinePage>('/timeline', { ...options, query });
}
