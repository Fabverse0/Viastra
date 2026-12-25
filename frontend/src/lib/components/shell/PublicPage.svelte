<script lang="ts">
	import type { Snippet } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';

	let {
		heading,
		detail,
		children,
		footer
	}: { heading: string; detail: string; children: Snippet; footer?: Snippet } = $props();
</script>

<!-- A page outside of the menu: signing in, and an address that cannot be opened. -->
<div
	class="mx-auto flex w-full max-w-md flex-1 flex-col justify-center gap-6 px-4 pt-[calc(1.5rem+env(safe-area-inset-top))] pb-[calc(1.5rem+env(safe-area-inset-bottom))]"
>
	<header class="px-2 text-group">{m.app_name()}</header>
	<main class="card py-7">
		<h1 class="text-greeting wrap-anywhere">{heading}</h1>
		<p class="mt-3 mb-6 text-ink-soft">{detail}</p>
		{@render children()}
	</main>
	{#if footer}<footer class="px-2">{@render footer()}</footer>{/if}
</div>
