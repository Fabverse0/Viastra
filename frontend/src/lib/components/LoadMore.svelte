<script lang="ts">
	import { tick } from 'svelte';
	import { rememberFocus } from '#lib/data/focus.js';
	import type { Resource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		resource,
		list,
		onmore
	}: {
		resource: Resource<unknown>;
		/** The list that grows. */
		list: HTMLElement | undefined;
		/** Changes the state that the resource loads from. */
		onmore: () => void;
	} = $props();

	async function more() {
		if (resource.loading) return;
		const [rows, shown] = [list, list?.childElementCount ?? 0];
		// This button disappears with the last page. The first new row comes next then.
		const restoreFocus = rememberFocus(() =>
			rows?.children[shown]?.querySelector<HTMLElement>('a')
		);
		onmore();
		await tick();
		await resource.settled();
		await restoreFocus();
	}
</script>

<button type="button" class="button" aria-disabled={resource.loading} onclick={more}>
	{m.load_more()}
</button>
