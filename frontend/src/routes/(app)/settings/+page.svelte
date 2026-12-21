<script lang="ts">
	import BackendStatus from '#lib/components/BackendStatus.svelte';
	import LanguageSwitch from '#lib/components/LanguageSwitch.svelte';
	import SignOutButton from '#lib/components/SignOutButton.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head>
	<title>{m.nav_settings()} | {m.app_name()}</title>
</svelte:head>

<div class="max-w-xl">
	<h1 class="text-2xl font-semibold">{m.nav_settings()}</h1>

	<section class="mt-8">
		<h2 class="mb-2 font-semibold">{m.language_heading()}</h2>
		<LanguageSwitch />
	</section>

	<section class="mt-8">
		<h2 class="mb-2 font-semibold">{m.account_heading()}</h2>
		<p class="mb-2 wrap-anywhere">{m.signed_in_as({ name: data.user.name })}</p>
		<div class="flex flex-col items-start gap-2">
			<SignOutButton />
			<SignOutButton everywhere />
		</div>
	</section>

	<section class="mt-8">
		<BackendStatus />
	</section>
</div>
