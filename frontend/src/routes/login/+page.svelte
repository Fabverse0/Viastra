<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import GoogleLogoIcon from 'phosphor-svelte/lib/GoogleLogoIcon';
	import { googleLoginPath } from '#lib/api/auth.js';
	import { ApiError } from '#lib/api/client.js';
	import { serverWake } from '#lib/api/server-wake.svelte.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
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
	let failure = $state.raw<ApiError>();

	// Signing in leaves the app, so the server has to be up first. Ask early, to have it ready.
	onMount(() => void serverWake.wait());

	async function signIn(event: MouseEvent) {
		// A click that opens a new tab or window stays with the browser.
		if (event.ctrlKey || event.metaKey || event.shiftKey) return;
		event.preventDefault();
		failure = undefined;
		if ((await serverWake.wait()) === 'starting') {
			failure = new ApiError('http', 503, 'server_starting');
		} else {
			location.assign(googleLoginPath);
		}
	}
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
	<ErrorNote error={failure} />
	<!-- Handled by the backend, so the browser has to leave the SPA. -->
	<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
	<a class="button-solid w-full" href={googleLoginPath} rel="external" onclick={signIn}>
		<GoogleLogoIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{m.login_google()}
	</a>
	{#snippet footer()}
		<LanguageSwitch />
	{/snippet}
</PublicPage>
