<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import AppNav from '#lib/components/AppNav.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// The navigation sits beside the content on a wide screen and below it on a phone. It moves in
	// the DOM too, so keyboard focus follows what is on screen. Same width as Tailwind's md.
	const wide = new MediaQuery('min-width: 48rem');
</script>

<a href="#content" class="sr-only focus:not-sr-only focus:p-3 focus:underline">
	{m.skip_to_content()}
</a>

<div class="flex flex-1 flex-col md:flex-row">
	{#if wide.current}
		<AppNav />
	{/if}
	<main id="content" tabindex="-1" class="min-w-0 flex-1 px-6 py-8">
		{@render children()}
	</main>
	{#if !wide.current}
		<AppNav />
	{/if}
</div>
