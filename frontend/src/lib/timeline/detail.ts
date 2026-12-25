import { getAchievement } from '#lib/api/achievements.js';
import { ApiError } from '#lib/api/client.js';
import { getLinks, type LinkType } from '#lib/api/links.js';
import { getVisionItem, getWish } from '#lib/api/manifesting.js';
import { getReview } from '#lib/api/reviews.js';
import { formatDay } from '#lib/dates.js';
import { reviewLabel } from '#lib/notes/targets.js';
import { m } from '#lib/paraglide/messages.js';

type Detail = {
	title: string;
	subtitle: string;
	body: string;
	archived?: boolean;
	goalId?: string | null;
	/** The item as the links know it. */
	ref: { type: LinkType; id: string };
};

export async function detail(type: string, id: string, signal: AbortSignal) {
	const item = await load(type, id, signal);
	return { ...item, links: await getLinks(item.ref.type, item.ref.id, { signal }) };
}

// These items have no standalone route yet. Fetch only the one opened by the reader.
async function load(type: string, id: string, signal: AbortSignal): Promise<Detail> {
	switch (type) {
		case 'achievement': {
			const item = await getAchievement(id, { signal });
			return {
				ref: { type, id },
				title: item.title,
				subtitle: formatDay(item.date),
				body: item.description,
				archived: !!item.archivedAt,
				goalId: item.goalId
			};
		}
		case 'wishlist_item': {
			const item = await getWish(id, { signal });
			return {
				ref: { type, id },
				title: item.title,
				subtitle: m.note_wish(),
				body: item.description,
				archived: !!item.archivedAt,
				goalId: item.promotedGoal?.id ?? item.rewardGoal?.id
			};
		}
		case 'vision_item': {
			const item = await getVisionItem(id, { signal });
			return {
				ref: { type, id },
				title: item.title,
				subtitle: m.note_vision(),
				body: item.description,
				archived: !!item.archivedAt
			};
		}
		case 'weekly':
		case 'monthly':
		case 'yearly': {
			const item = await getReview(type, id, { signal });
			if (!item.id) throw new ApiError('http', 404, 'not_found');
			return {
				ref: { type: 'review', id: item.id },
				title: reviewLabel(type),
				subtitle: formatDay(item.periodStart),
				body: [item.content, item.nextFocus].filter(Boolean).join('\n\n')
			};
		}
		default:
			throw new ApiError('http', 404, 'not_found');
	}
}
