import { tick } from 'svelte';
import { collectPages } from '#lib/data/pages.js';
import { useResource } from '#lib/data/resource.svelte.js';

export function usePages<P extends { nextCursor: string | null }, T extends { id: string }>(
	load: (cursor: string | undefined, signal: AbortSignal) => Promise<P>,
	read: (page: P) => T[]
) {
	let wanted = 1;
	const resource = useResource(async (signal) => {
		const pages = wanted;
		const page = await collectPages(pages, (cursor) => load(cursor, signal), read);
		const items = [...new Map(page.items.map((item) => [item.id, item])).values()];
		return { items, hasMore: page.hasMore, pages };
	});

	async function more(event: MouseEvent & { currentTarget: HTMLButtonElement }) {
		if (resource.loading || !resource.data) return;
		const button = event.currentTarget;
		// focusAfterRetry may move there first, when this load also removes an error and the button.
		const box = button.closest('[tabindex]');
		const last = resource.data.items.at(-1)?.id;
		// Counted from what is shown, so that pressing again after a failure asks for one page.
		wanted = resource.data.pages + 1;
		await resource.reload();
		await tick();
		if (![button, box, document.body].includes(document.activeElement as HTMLElement)) return;
		const { items } = resource.data;
		const at = items.findIndex((item) => item.id === last);
		const first = at < 0 ? undefined : items[at + 1];
		if (first) document.getElementById('entry-' + first.id)?.focus();
		else if (!button.isConnected) document.getElementById('content')?.focus();
	}
	return { resource, more };
}
