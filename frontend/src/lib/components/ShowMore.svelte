<script lang="ts" generics="Item">
	import { tick, type Snippet } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';

	let {
		items,
		limit,
		children
	}: {
		items: Item[];
		/** How many are shown at first. One more is shown right away instead of a button for it. */
		limit: number;
		children: Snippet<[Item[]]>;
	} = $props();

	let all = $state(false);
	let box: HTMLElement;
	const shown = $derived(all || items.length <= limit + 1 ? items : items.slice(0, limit));

	async function show() {
		const next = shown.length;
		all = true;
		await tick();
		// The button is gone, so continue at the first one that is new.
		const row = box.querySelectorAll('li')[next];
		if (!row) return;
		const link = row.querySelector<HTMLElement>('a');
		if (!link) row.tabIndex = -1;
		(link ?? row).focus();
	}
</script>

<div bind:this={box}>
	{@render children(shown)}
	{#if shown.length < items.length}
		<button type="button" class="button-quiet -ml-3" onclick={show}>
			{m.task_more({ count: items.length - shown.length })}
		</button>
	{/if}
</div>
