<script lang="ts">
	import SignOutButton from '#lib/components/SignOutButton.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
</script>

<div class="flex flex-wrap items-center justify-between gap-4 border-b px-6 py-3">
	<p class="min-w-0 wrap-anywhere">{m.signed_in_as({ name: data.user.name })}</p>
	<SignOutButton />
</div>

{@render children()}
