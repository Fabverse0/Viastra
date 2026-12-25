<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { resolve } from '$app/paths';
	import { connectLive } from '#lib/api/live.js';
	import AppNav from '#lib/components/AppNav.svelte';
	import { refreshAll } from '#lib/data/resource.svelte.js';
	import { session, watchUser } from '#lib/data/session.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { refreshPush } from '#lib/push.js';
	import type { LayoutProps } from './$types';

	let { children, data }: LayoutProps = $props();
	/** The person this page was opened for. Loading the data again must not hide a change. */
	const owner = untrack(() => data.user.id);

	// The navigation sits beside the content on a wide screen and below it on a phone. It moves in
	// the DOM too, so keyboard focus follows what is on screen. Same width as Tailwind's md.
	const wide = new MediaQuery('min-width: 48rem');

	// A browser may replace its push subscription. This never asks for permission.
	onMount(() => void refreshPush(owner).catch(() => undefined));

	// This page only opens with a session, and may still know that an earlier one ended.
	$effect(() => {
		session.ended = false;
	});

	$effect(() => watchUser(owner));
	$effect(() => {
		if (data.user.id !== owner) session.ended = true;
	});

	// Shows changes from other devices, and the new day when the app is opened again.
	$effect(() => {
		if (session.ended) return;
		return connectLive({
			onChange: () => void refreshAll(),
			onSignedOut: () => (session.ended = true)
		});
	});
</script>

<a
	href="#content"
	class="sr-only focus:not-sr-only focus:fixed focus:top-4 focus:left-4 focus:z-50 focus:rounded-block focus:bg-sheet focus:p-3"
>
	{m.skip_to_content()}
</a>

<div role="alert">
	{#if session.ended}
		<p class="bg-late-soft px-4 pt-[calc(0.75rem+env(safe-area-inset-top))] pb-3 text-late">
			{m.session_ended()}
			<a class="font-semibold underline underline-offset-4" href={resolve('/login')}>
				{m.sign_in_again()}
			</a>
		</p>
	{/if}
</div>

<AppNav wide={wide.current}>
	{@render children()}
</AppNav>
