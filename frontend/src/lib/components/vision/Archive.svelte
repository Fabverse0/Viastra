<script lang="ts" generics="Item extends { id: string }">
	import type { Snippet } from 'svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import { Action, useResource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import VisionError from './VisionError.svelte';

	let {
		load,
		restore,
		name,
		row
	}: {
		load: (signal: AbortSignal) => Promise<Item[]>;
		restore: (id: string) => Promise<unknown>;
		/** Says which item a button is about. */
		name: (item: Item) => string;
		row: Snippet<[Item]>;
	} = $props();

	let shown = $state(false);
	const action = new Action();
	const list = useResource(
		async (signal) => (shown ? await load(signal) : []),
		() => String(shown)
	);

	function putBack({ id }: Item) {
		void action.run(async () => {
			await restore(id);
			list.data = list.data?.filter((item) => item.id !== id);
		});
	}
</script>

<!-- On a phone the last row needs room to scroll out from under a message with undo. -->
<section class="mt-4 px-2 max-md:pb-16">
	<h2 class="sr-only">{m.tasks_archived()}</h2>
	<label class="choice w-fit">
		<input type="checkbox" bind:checked={shown} />
		{m.show_archive()}
	</label>
	{#if shown}
		<Loadable resource={list}>
			{#snippet children(items: Item[])}
				<ul class="mt-1">
					{#each items as item (item.id)}
						<li class="flex items-center gap-3 border-t border-hairline py-2">
							<div class="min-w-0 flex-1 wrap-anywhere">{@render row(item)}</div>
							<button
								type="button"
								class="button"
								aria-disabled={action.pending}
								onclick={() => putBack(item)}
							>
								{m.restore()}<span class="sr-only">: {name(item)}</span>
							</button>
						</li>
					{:else}
						<li class="py-3 text-ink-soft">{m.archive_empty()}</li>
					{/each}
				</ul>
			{/snippet}
		</Loadable>
		<VisionError error={action.error} />
	{/if}
</section>
