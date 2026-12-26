<script lang="ts">
	import type { Snippet } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';

	let {
		title,
		detail,
		tabs,
		actions
	}: {
		/** Also becomes the title of the browser tab. */
		title: string;
		detail?: string;
		/** The Tabs of the page. */
		tabs?: Snippet;
		/** At most two buttons. */
		actions?: Snippet;
	} = $props();
</script>

<svelte:head>
	<title>{title} | {m.app_name()}</title>
</svelte:head>

<!-- Plain blocks on a phone, so that a long title flows around the buttons in the corner. -->
<div class="mb-5 md:flex md:flex-wrap md:items-center md:gap-x-6 md:gap-y-4">
	<div class="md:min-w-0 md:flex-1">
		<h1 class="text-page wrap-anywhere">
			<!-- One word goes below the round buttons of a phone before it breaks beside them. -->
			<span class={{ 'inline-block max-w-full': !title.includes(' ') }}>{title}</span>
		</h1>
		{#if detail}<p class="mt-2 text-muted-foreground">{detail}</p>{/if}
	</div>
	{#if actions}
		<div class="flex flex-wrap gap-2 max-md:mt-4">{@render actions()}</div>
	{/if}
	{#if tabs}
		<!-- Below the round buttons in the corner of a phone, which would leave no room for the last tab. -->
		<div class="max-md:clear-both max-md:pt-4 md:w-full">{@render tabs()}</div>
	{/if}
</div>
