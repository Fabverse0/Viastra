<script lang="ts">
	import AppNav from '#lib/components/AppNav.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<a href="#content" class="sr-only focus:not-sr-only focus:p-3 focus:underline">
	{m.skip_to_content()}
</a>

<div class="flex flex-1 flex-col md:flex-row">
	<AppNav />
	<main id="content" tabindex="-1" class="min-w-0 flex-1 px-6 py-8">
		{@render children()}
	</main>
</div>
