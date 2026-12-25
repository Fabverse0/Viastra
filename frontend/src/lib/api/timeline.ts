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

/**
 * What GitHub and WakaTime add once the user has connected them. The page of the timeline
 * has to learn these before it offers to connect: `listTimeline` returns them as well.
 */
export type ServiceTimelineItem = Pick<
	TimelineItem,
	'id' | 'occurredAt' | 'day' | 'entityId'
> & { entityDate: string; goalId: null } & (
		| {
				type: 'commits.recorded';
				source: 'github';
				entityType: 'github_repo';
				/** The repository with its owner. */
				title: string;
				commits: number;
		  }
		| {
				type: 'coding.recorded';
				source: 'wakatime';
				entityType: 'coding_day';
				/** In full minutes. */
				seconds: number;
				/** At most three, the longest first. */
				projects: string[];
		  }
	);

export type TimelinePage = { items: TimelineItem[]; nextCursor: string | null };
export type TimelineFilters = { from?: string; to?: string; limit?: number; cursor?: string };

export function listTimeline(query: TimelineFilters = {}, options?: ApiOptions) {
	return request<TimelinePage>('/timeline', { ...options, query });
}
