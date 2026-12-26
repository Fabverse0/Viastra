import type { Goal } from '#lib/api/goals.js';
import type { LinkedGoal, Wish } from '#lib/api/manifesting.js';
import { currentDay, formatShortDay } from '#lib/dates.js';
import { statusLabels } from '#lib/goals/describe.js';
import { formatNumber } from '#lib/numbers.js';
import { m } from '#lib/paraglide/messages.js';
import { isBare, wishState } from './wish';

/** For example "11 Des 2026", for a day that starts at 03.00. */
export function fulfilledDay(fulfilledAt: string, timeZone: string): string {
	return formatShortDay(currentDay(timeZone, new Date(fulfilledAt)));
}

/** For example "Terkunci sampai Lari 500 km tercapai · 24% tercapai · Sekitar 1.250.000". */
export function describeWish(wish: Wish, goal: Goal | undefined, timeZone: string): string {
	const parts: string[] = [];
	const state = wishState(wish);
	if (state === 'fulfilled' && wish.fulfilledAt !== null) {
		parts.push(m.wish_fulfilled_on({ date: fulfilledDay(wish.fulfilledAt, timeZone) }));
	} else if (state === 'locked' && wish.rewardGoal) {
		parts.push(m.wish_locked_until({ goal: wish.rewardGoal.title }));
		if (typeof goal?.progress === 'number') {
			parts.push(m.goal_percent({ percent: goal.progress }));
		}
	} else {
		parts.push(m.wish_open());
	}
	if (wish.estimatedPrice !== null) {
		parts.push(m.wish_price_about({ price: formatNumber(wish.estimatedPrice) }));
	}
	if (wish.promotedGoal) parts.push(m.wish_promoted());
	else if (state === 'open' && isBare(wish)) parts.push(m.wish_bare());
	return parts.join(' · ');
}

/** The title, and what became of a goal that cannot be reached any more. */
export function goalName({
	title,
	status,
	archivedAt
}: Pick<LinkedGoal, 'title' | 'status' | 'archivedAt'>): string {
	if (archivedAt !== null) return m.wish_reward_was({ title, status: m.tasks_archived() });
	if (status === 'active' || status === 'paused') return title;
	return m.wish_reward_was({ title, status: statusLabels[status]() });
}

export function siteOf(address: string): string {
	return new URL(address).hostname.replace(/^www\./, '');
}
