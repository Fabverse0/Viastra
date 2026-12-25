import { request, type ApiOptions } from './client';
import type { ReviewKind } from './reviews';

type ResultFields = {
	id: string;
	/** Plain text around the match. Render it as text, because it may contain what looks like HTML. */
	snippet: string;
	title: string | null;
	date: string | null;
	kind: ReviewKind | null;
	goalId: string | null;
	completed: boolean;
};

type Result<Type extends string, Known extends Partial<ResultFields> = object> = {
	type: Type;
} & Omit<ResultFields, keyof Known> &
	Known;

export type SearchResult =
	| Result<'note', { title: string }>
	| Result<'goal', { title: string }>
	/** The date is the due date. */
	| Result<'milestone', { title: string; goalId: string }>
	/** The date is the due date. */
	| Result<'task', { title: string }>
	| Result<'inbox_item', { title: null }>
	/** The date is the day of the log. */
	| Result<'daily_log', { title: null; date: string }>
	/** The date is the start of the period. */
	| Result<'review', { title: null; date: string; kind: ReviewKind }>
	/** The date is the day it was achieved. Completed is always false. */
	| Result<'achievement', { title: string; date: string }>
	| Result<'affirmation', { title: null }>
	| Result<'vision_item', { title: string }>
	/** Completed means fulfilled. */
	| Result<'wishlist_item', { title: string }>
	/** The date is its first day. */
	| Result<'event', { title: string; date: string }>;

export type SearchType = SearchResult['type'];
export type SearchFilters = { q: string; types?: SearchType[]; limit?: number };
export type SearchPage = { results: SearchResult[]; hasMore: boolean };

/** Searches every type when types is omitted or empty. */
export function search({ q, types, limit }: SearchFilters, options?: ApiOptions) {
	return request<SearchPage>('/search', {
		...options,
		query: { q, types: types?.length ? types.join(',') : undefined, limit }
	});
}
