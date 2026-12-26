import type { Component } from 'svelte';
import type { IconComponentProps } from 'phosphor-svelte';
import BinocularsIcon from 'phosphor-svelte/lib/BinocularsIcon';
import CalendarBlankIcon from 'phosphor-svelte/lib/CalendarBlankIcon';
import CheckSquareIcon from 'phosphor-svelte/lib/CheckSquareIcon';
import ClipboardTextIcon from 'phosphor-svelte/lib/ClipboardTextIcon';
import GiftIcon from 'phosphor-svelte/lib/GiftIcon';
import NotebookIcon from 'phosphor-svelte/lib/NotebookIcon';
import SunIcon from 'phosphor-svelte/lib/SunIcon';
import TargetIcon from 'phosphor-svelte/lib/TargetIcon';
import QuestionIcon from 'phosphor-svelte/lib/QuestionIcon';
import TrayIcon from 'phosphor-svelte/lib/TrayIcon';
import TrophyIcon from 'phosphor-svelte/lib/TrophyIcon';
import { resolve } from '$app/paths';
import type { SearchResult } from '#lib/api/search.js';
import { formatShortDay } from '#lib/dates.js';
import type { Attention } from '#lib/components/shell/attention.js';
import { calendarHref, reviewLabel } from '#lib/notes/targets.js';
import { m } from '#lib/paraglide/messages.js';

/** Something that can be opened from the search panel. */
export type Entry = {
	key: string;
	href: string;
	icon: Component<IconComponentProps>;
	title: string;
	detail: string;
	late?: boolean;
};

const join = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' · ');

export function searchEntry(result: SearchResult): Entry {
	const { id, type, snippet, completed } = result;
	const key = `${type}-${id}`;
	const due = result.date && m.search_due({ date: formatShortDay(result.date) });
	const done = completed && m.search_done();
	switch (type) {
		case 'task':
			return {
				key,
				icon: CheckSquareIcon,
				href: resolve('/(app)/tasks/[id]', { id }),
				title: result.title,
				detail: join(m.search_task(), due, done)
			};
		case 'goal':
			return {
				key,
				icon: TargetIcon,
				href: resolve('/(app)/goals/[id]', { id }),
				title: result.title,
				detail: join(m.search_goal(), done)
			};
		case 'milestone':
			return {
				key,
				icon: TargetIcon,
				href: resolve('/(app)/goals/[id]', { id: result.goalId }),
				title: result.title,
				detail: join(m.search_milestone(), due, done)
			};
		case 'note':
			return {
				key,
				icon: NotebookIcon,
				href: resolve('/(app)/notes/[id]', { id }),
				title: result.title,
				detail: join(m.search_note(), snippet)
			};
		case 'inbox_item':
			return {
				key,
				icon: TrayIcon,
				href: resolve('/(app)/inbox') + (completed ? '?view=processed' : ''),
				title: snippet,
				detail: join(m.search_inbox(), completed && m.search_sorted())
			};
		case 'daily_log':
			return {
				key,
				icon: SunIcon,
				href: resolve('/(app)/log/[date]', { date: result.date }),
				title: snippet,
				detail: join(m.search_log(), formatShortDay(result.date))
			};
		case 'review':
			return {
				key,
				icon: ClipboardTextIcon,
				href: resolve('/(app)/reviews/[kind]/[date]', { kind: result.kind, date: result.date }),
				title: snippet,
				detail: join(reviewLabel(result.kind), formatShortDay(result.date))
			};
		case 'achievement':
			return {
				key,
				icon: TrophyIcon,
				href: resolve('/(app)/achievements/[id]', { id }),
				title: result.title,
				detail: join(m.note_achievement(), formatShortDay(result.date))
			};
		case 'wishlist_item':
			return {
				key,
				icon: GiftIcon,
				href: resolve('/(app)/vision/wishlist/[id]', { id }),
				title: result.title,
				detail: join(m.note_wish(), completed && m.search_fulfilled())
			};
		case 'vision_item':
			return {
				key,
				icon: BinocularsIcon,
				href: resolve('/(app)/vision/board/[id]', { id }),
				title: result.title,
				detail: m.nav_vision_board()
			};
		case 'event':
			return {
				key,
				icon: CalendarBlankIcon,
				href: calendarHref({ event: id }),
				title: result.title,
				detail: join(m.note_event(), formatShortDay(result.date))
			};
		case 'affirmation':
			return {
				key,
				icon: BinocularsIcon,
				href: resolve('/(app)/vision') + '?view=affirmations',
				title: snippet,
				detail: m.nav_affirmations()
			};
	}
}

/** What needs a decision: late tasks first, then the Inbox and what AI proposed. */
export function attentionEntries({
	late,
	inbox,
	inboxMore,
	proposals,
	proposalsMore
}: Attention): Entry[] {
	const entries: Entry[] = late.map(({ id, title, dueDate }) => ({
		key: `task-${id}`,
		icon: CheckSquareIcon,
		href: resolve('/(app)/tasks/[id]', { id }),
		title,
		detail: dueDate ? m.shell_late_since({ date: formatShortDay(dueDate) }) : m.shell_late(),
		late: true
	}));
	if (inbox > 0) {
		entries.push({
			key: 'inbox',
			icon: TrayIcon,
			href: resolve('/(app)/inbox'),
			title: m.nav_inbox(),
			detail: m.shell_inbox_count({ count: inboxMore ? `${inbox}+` : `${inbox}` })
		});
	}
	if (proposals > 0) {
		entries.push({
			key: 'ai-proposals',
			icon: QuestionIcon,
			href: `${resolve('/(app)/settings/ai')}?view=proposals`,
			title: m.ai_attention(),
			// The text of a proposal is never shown here, where it would look like the app's own.
			detail: m.ai_attention_count({ count: proposalsMore ? `${proposals}+` : `${proposals}` })
		});
	}
	return entries;
}
