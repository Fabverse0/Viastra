<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import Toaster from '#lib/components/ui/Toaster.svelte';
	import { session } from '#lib/data/session.svelte.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { children }: LayoutProps = $props();

	$effect(() => {
		if (session.accountChanged) toast.hide();
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}
{#if !session.accountChanged}<Toaster />{/if}
