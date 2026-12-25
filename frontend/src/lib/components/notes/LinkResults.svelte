<script lang="ts">
	import { search } from '#lib/api/search.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { focusAfterRetry } from '#lib/notes/focus.svelte.js';
	import { typingPause } from '#lib/notes/pause.js';
	import { itemTitle, itemType, linkTypes, type Found } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	let {
		query,
		exclude,
		onpick
	}: { query: string; exclude?: string; onpick: (item: Found) => void } = $props();
	const matches = useResource(async (signal) => {
		const q = query;
		await typingPause(signal);
		const { results, hasMore } = await search({ q, types: linkTypes, limit: 20 }, { signal });
		return {
			hasMore,
			results: results.filter(
				(item): item is Found =>
					item.type !== 'inbox_item' &&
					item.type !== 'affirmation' &&
					!(item.type === 'note' && item.id === exclude)
			)
		};
	});
</script>

<div tabindex="-1" {@attach focusAfterRetry(matches)}>
	<Loadable resource={matches}>
		{#snippet children({ results, hasMore }: Loaded<typeof matches>)}
			<ul>
				{#each results as item (item.type + item.id)}
					<li>
						<button
							type="button"
							class="flex min-h-12 w-full flex-col items-start py-2 text-left wrap-anywhere"
							onclick={() => onpick(item)}
						>
							<span class="text-sm text-ink-soft">{itemType(item)}</span>
							<span class="font-semibold underline underline-offset-4">{itemTitle(item)}</span>
						</button>
					</li>
				{:else}<li role="status" class="pt-3">{m.note_no_result()}</li>
				{/each}
			</ul>
			{#if hasMore}<p>{m.note_refine()}</p>{/if}
		{/snippet}
	</Loadable>
</div>
