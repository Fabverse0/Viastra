<script lang="ts">
	import { page } from '$app/state';
	import GoogleLogoIcon from 'phosphor-svelte/lib/GoogleLogoIcon';
	import LanguageSwitch from '#lib/components/LanguageSwitch.svelte';
	import OfflineNote from '#lib/components/shell/OfflineNote.svelte';
	import PublicPage from '#lib/components/shell/PublicPage.svelte';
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

<PublicPage heading={m.login_heading()} detail={m.login_detail()}>
	<OfflineNote />
	{#if code}
		<p role="alert" class="mb-4 rounded-block bg-late-soft px-4 py-3 font-semibold text-late">
			{(messages.get(code) ?? m.login_error_failed)()}
		</p>
	{/if}
	<!-- Handled by the backend, so the browser has to leave the SPA. -->
	<a class="button-solid w-full" href="/api/auth/google/login" rel="external">
		<GoogleLogoIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{m.login_google()}
	</a>
	{#snippet footer()}
		<LanguageSwitch />
	{/snippet}
</PublicPage>
