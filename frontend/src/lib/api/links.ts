import { pathSegment, request, type ApiOptions } from './client';
import type { ReviewKind } from './reviews';

type ItemFields = {
	id: string;
	title: string | null;
	date: string | null;
	kind: ReviewKind | null;
	goalId: string | null;
	archived: boolean;
};

type Item<Type extends string, Known extends Partial<ItemFields> = { title: string }> = {
	type: Type;
} & Omit<ItemFields, keyof Known> &
	Known;

/** One end of a link, with its current title. */
export type LinkedItem =
	| Item<'note'>
	| Item<'goal'>
	/** Also archived when its goal is. */
	| Item<'milestone', { title: string; goalId: string }>
	| Item<'task'>
	| Item<'achievement'>
	| Item<'vision_item'>
	| Item<'wishlist_item'>
	/** The date is the day of the log. */
	| Item<'daily_log', { title: null; date: string }>
	/** The date is the start of the period. */
	| Item<'review', { title: null; date: string; kind: ReviewKind }>;

/**
 * Texts can link to events as [[event:id]], and the API returns them too. Not in LinkedItem while
 * the pages have no name and address for one. The date is the first day of the event.
 */
export type LinkedEvent = Item<'event', { title: string; date: string }>;

export type LinkType = LinkedItem['type'];
export type LinkList = { items: LinkedItem[]; hasMore: boolean };
export type ItemLinks = {
	/** What the item's text links to, in the order of the text. */
	links: LinkList;
	/** The notes, daily logs and reviews that link to the item, the newest first. */
	backlinks: LinkList;
};

/** Links to items that do not exist are left out. Each list holds at most 100 items. */
export async function getLinks(
	type: LinkType | LinkedEvent['type'],
	id: string,
	options?: ApiOptions
) {
	return request<ItemLinks>(`/links/${pathSegment(type)}/${pathSegment(id)}`, options);
}

/** Markdown for a link. It keeps working when the item gets a new title. */
export function linkMarkdown(type: LinkType | LinkedEvent['type'], id: string, label = '') {
	const text = label
		.replace(/\s+/g, ' ')
		.replaceAll('[', '(')
		.replaceAll(']', ')')
		.replaceAll('|', '-')
		.trim();
	return `[[${type}:${id}${text && `|${text}`}]]`;
}
