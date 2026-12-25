<script lang="ts" generics="Item extends { id: string }">
	import { tick, untrack, type Snippet } from 'svelte';
	import { watchRows, withKept } from '#lib/data/kept.js';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Loaded, type Resource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import Loadable from './Loadable.svelte';

	let {
		load,
		empty,
		row
	}: {
		/** Loads one page. Put the list in a {#key} when it has to show something else. */
		load: (
			cursor: string | undefined,
			signal: AbortSignal
		) => Promise<{ items: Item[]; nextCursor: string | null }>;
		empty: string;
		/** Has to be a list item. */
		row: Snippet<[Item]>;
	} = $props();

	let pages = 1;
	let adding = $state(false);
	let list = $state<HTMLUListElement>();

	const isKept = watchRows();

	const resource: Resource<{ items: Item[]; hasMore: boolean }> = useResource((signal) =>
		untrack(async () => {
			const { items, hasMore } = await collectPages(
				pages,
				(cursor) => load(cursor, signal),
				(page) => page.items
			);
			// An item that got another place between two requests is on both pages.
			const loaded = [...new Map(items.map((item) => [item.id, item])).values()];
			// A row can leave because of another device, or because new ones push it off the page.
			return { items: withKept(resource.data?.items ?? [], loaded, isKept), hasMore };
		})
	);

	async function addPage() {
		if (adding) return;
		const before = (resource.data?.items ?? []).map(({ id }) => id);
		adding = true;
		pages++;
		await resource.reload();
		if (resource.error !== undefined) pages--;
		adding = false;
		await tick();
		const added = resource.data?.items.findIndex(({ id }) => !before.includes(id)) ?? -1;
		const first = list?.children[added];
		if (!(first instanceof HTMLElement)) return;
		// The button moves down or goes away, so continue at the first item that is new.
		first.tabIndex = -1;
		first.focus();
	}
</script>

<Loadable {resource}>
	{#snippet children({ items, hasMore }: Loaded<typeof resource>)}
		<ul bind:this={list} aria-busy={resource.loading}>
			{#each items as item (item.id)}
				{@render row(item)}
			{:else}
				<li class="py-3 text-ink-soft">{empty}</li>
			{/each}
		</ul>
		{#if hasMore}
			<button type="button" class="button mt-4" aria-disabled={adding} onclick={addPage}>
				{m.load_more()}
			</button>
		{/if}
	{/snippet}
</Loadable>
