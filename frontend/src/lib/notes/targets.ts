import { resolve } from '$app/paths';
import type { LinkedItem, LinkType } from '#lib/api/links.js';
import type { ReviewKind } from '#lib/api/reviews.js';
import type { SearchResult } from '#lib/api/search.js';
import { formatShortDay } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';

export type Found = Extract<SearchResult, { type: LinkType }>;
export type Target = LinkedItem | Found;
export const linkTypes: LinkType[] = [
	'goal',
	'task',
	'milestone',
	'note',
	'daily_log',
	'review',
	'achievement',
	'wishlist_item',
	'vision_item'
];

export function reviewLabel(kind: ReviewKind) {
	return { weekly: m.note_review_week, monthly: m.note_review_month, yearly: m.note_review_year }[
		kind
	]();
}

export function itemType(item: Target) {
	if (item.type === 'review') return reviewLabel(item.kind);
	return {
		note: m.note_note,
		task: m.note_task,
		goal: m.note_goal,
		milestone: m.note_milestone,
		daily_log: m.nav_log,
		achievement: m.note_achievement,
		wishlist_item: m.note_wish,
		vision_item: m.note_vision
	}[item.type]();
}

export function itemTitle(item: Target) {
	return item.title ?? formatShortDay(item.date);
}

export function itemHref(item: Target) {
	const { type, id } = item;
	switch (item.type) {
		case 'goal':
			return resolve('/(app)/goals/[id]', { id });
		case 'task':
			return resolve('/(app)/tasks/[id]', { id });
		case 'note':
			return resolve('/(app)/notes/[id]', { id });
		case 'milestone':
			return resolve('/(app)/goals/[id]', { id: item.goalId });
		case 'daily_log':
			return resolve('/(app)/log/[date]', { date: item.date });
		case 'review':
			return resolve('/(app)/timeline/[type]/[id]', { type: item.kind, id: item.date });
		default:
			return resolve('/(app)/timeline/[type]/[id]', { type, id });
	}
}
