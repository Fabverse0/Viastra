<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import Toaster from '#lib/components/ui/Toaster.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<header class="border-b px-6 pt-[calc(0.75rem+env(safe-area-inset-top))] pb-3">
	<span class="font-semibold">{m.app_name()}</span>
</header>

{@render children()}
<Toaster />
