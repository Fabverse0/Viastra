<script lang="ts" generics="Item extends { id: string }">
	import { tick, untrack, type Snippet } from 'svelte';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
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

	const resource = useResource((signal) =>
		untrack(async () => {
			const { items, hasMore } = await collectPages(
				pages,
				(cursor) => load(cursor, signal),
				(page) => page.items
			);
			// An item that got another place between two requests is on both pages.
			return { items: [...new Map(items.map((item) => [item.id, item])).values()], hasMore };
		})
	);

	async function addPage() {
		if (adding) return;
		const before = resource.data?.items.length ?? 0;
		adding = true;
		pages++;
		await resource.reload();
		if (resource.error !== undefined) pages--;
		adding = false;
		await tick();
		const first = list?.children[before];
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
				<li class="py-3 text-muted-foreground">{empty}</li>
			{/each}
		</ul>
		{#if hasMore}
			<button
				type="button"
				class="button mt-4 aria-disabled:opacity-60"
				aria-disabled={adding}
				onclick={addPage}
			>
				{m.load_more()}
			</button>
		{/if}
	{/snippet}
</Loadable>
