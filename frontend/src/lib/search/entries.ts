import type { Component } from 'svelte';
import type { IconComponentProps } from 'phosphor-svelte';
import CheckSquareIcon from 'phosphor-svelte/lib/CheckSquareIcon';
import NotebookIcon from 'phosphor-svelte/lib/NotebookIcon';
import SunIcon from 'phosphor-svelte/lib/SunIcon';
import TargetIcon from 'phosphor-svelte/lib/TargetIcon';
import TrayIcon from 'phosphor-svelte/lib/TrayIcon';
import { resolve } from '$app/paths';
import type { SearchResult, SearchType } from '#lib/api/search.js';
import { formatShortDay } from '#lib/dates.js';
import type { Attention } from '#lib/components/shell/attention.js';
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

/** The types with a page to open. Reviews, achievements and the vision board have none yet. */
export const searchable = [
	'task',
	'goal',
	'milestone',
	'note',
	'inbox_item',
	'daily_log'
] as const satisfies SearchType[];

const join = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' · ');

/** Undefined for a result without a page. */
export function searchEntry(result: SearchResult): Entry | undefined {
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
	}
}

/** What needs a decision: late tasks first, then the Inbox. */
export function attentionEntries({ late, inbox, inboxMore }: Attention): Entry[] {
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
	return entries;
}
