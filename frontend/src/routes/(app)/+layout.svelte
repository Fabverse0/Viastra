<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import { resolve } from '$app/paths';
	import { connectLive } from '#lib/api/live.js';
	import AppNav from '#lib/components/AppNav.svelte';
	import { refreshAll } from '#lib/data/resource.svelte.js';
	import { session, watchSignIn } from '#lib/data/session.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';

	let { children, data }: LayoutProps = $props();

	// The navigation sits beside the content on a wide screen and below it on a phone. It moves in
	// the DOM too, so keyboard focus follows what is on screen. Same width as Tailwind's md.
	const wide = new MediaQuery('min-width: 48rem');

	// This page only opens with a session, and may still know that an earlier one ended.
	$effect(() => {
		session.ended = false;
	});

	// Shows changes from other devices, and the new day when the app is opened again.
	$effect(() => {
		if (session.ended) return watchSignIn(data.user.id);
		return connectLive({
			onChange: () => void refreshAll(),
			onSignedOut: () => (session.ended = true)
		});
	});
</script>

<a href="#content" class="sr-only focus:not-sr-only focus:p-3 focus:underline">
	{m.skip_to_content()}
</a>

<div role="alert">
	{#if session.ended}
		<p class="border-b px-6 py-3">
			{m.session_ended()}
			<a class="font-semibold underline underline-offset-4" href={resolve('/login')}>
				{m.sign_in_again()}
			</a>
		</p>
	{/if}
</div>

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

<style>
	/* A control that keeps keyboard focus while its request runs. It looks like a disabled one. */
	:global([aria-disabled='true']) {
		cursor: not-allowed;
		opacity: 0.6;
	}
</style>
