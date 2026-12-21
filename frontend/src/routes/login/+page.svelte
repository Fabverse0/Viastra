<script lang="ts">
	import { page } from '$app/state';
	import LanguageSwitch from '#lib/components/LanguageSwitch.svelte';
	import { m } from '#lib/paraglide/messages.js';

	// Codes sent by the backend after an unsuccessful sign-in.
	const messages = new Map([
		['cancelled', m.login_error_cancelled],
		['expired', m.login_error_expired],
		['not_allowed', m.login_error_not_allowed]
	]);

	const code = $derived(page.url.searchParams.get('error'));
</script>

<svelte:head>
	<title>{m.login_title()}</title>
</svelte:head>

<main class="max-w-xl px-6 py-10">
	<h1 class="text-4xl font-semibold">{m.login_heading()}</h1>
	<p class="mt-2 text-muted-foreground">{m.login_detail()}</p>
	{#if code}
		<p role="alert" class="mt-6 text-destructive">
			{(messages.get(code) ?? m.login_error_failed)()}
		</p>
	{/if}
	<!-- Handled by the backend, so the browser has to leave the SPA. -->
	<a class="button mt-6" href="/api/auth/google/login" rel="external">{m.login_google()}</a>
	<div class="mt-10">
		<LanguageSwitch />
	</div>
</main>
