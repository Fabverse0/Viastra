import { tick } from 'svelte';
import { collectPages } from '#lib/data/pages.js';
import { useResource } from '#lib/data/resource.svelte.js';

export function usePages<P extends { nextCursor: string | null }, T extends { id: string }>(
	load: (cursor: string | undefined, signal: AbortSignal) => Promise<P>,
	read: (page: P) => T[]
) {
	let count = 1;
	const resource = useResource(async (signal) => {
		const page = await collectPages(count, (cursor) => load(cursor, signal), read);
		const items = [...new Map(page.items.map((item) => [item.id, item])).values()];
		return { items, hasMore: page.hasMore };
	});

	async function more(event: MouseEvent & { currentTarget: HTMLButtonElement }) {
		if (resource.loading) return;
		const button = event.currentTarget;
		const existing = new Set(resource.data?.items.map((item) => item.id));
		count++;
		await resource.reload();
		await tick();
		if (document.activeElement !== button && document.activeElement !== document.body) return;
		const first = resource.data?.items.find((item) => !existing.has(item.id));
		if (first) document.getElementById('entry-' + first.id)?.focus();
		else if (!button.isConnected) document.getElementById('content')?.focus();
	}
	return { resource, more };
}
