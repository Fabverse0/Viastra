import { rememberFocus } from '#lib/data/focus.js';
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

	async function more() {
		if (resource.loading || !resource.data) return;
		const last = resource.data.items.at(-1)?.id;
		// The button disappears with the last page. The first new entry comes next then.
		const restoreFocus = rememberFocus(() => {
			const items = resource.data?.items ?? [];
			const next = items[items.findIndex((item) => item.id === last) + 1];
			return next && document.getElementById('entry-' + next.id);
		});
		// Counted from what is shown, so that pressing again after a failure asks for one page.
		wanted = resource.data.pages + 1;
		await resource.reload();
		await resource.settled();
		await restoreFocus();
	}
	return { resource, more };
}
