<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale, setLocale } from '#lib/paraglide/runtime.js';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { children }: LayoutProps = $props();

	const otherLocale = getLocale() === 'id' ? 'en' : 'id';
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<header class="flex flex-wrap items-center justify-between gap-4 border-b px-6 py-3">
	<span class="font-semibold">{m.app_name()}</span>
	<!-- The label is written in the language it switches to. -->
	<button type="button" class="button" lang={otherLocale} onclick={() => setLocale(otherLocale)}>
		{m.switch_language()}
	</button>
</header>

{@render children()}
