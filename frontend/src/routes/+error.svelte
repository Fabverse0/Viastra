<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import PublicPage from '#lib/components/shell/PublicPage.svelte';
	import { m } from '#lib/paraglide/messages.js';

	const notFound = $derived(page.status === 404);
	const text = $derived.by(() => {
		if (notFound) return { heading: m.not_found_heading(), detail: m.not_found_detail() };
		// Without a connection the sign-in cannot be checked, so do not blame the server.
		// Read once: the message should not change under the reader before they retry.
		if (!navigator.onLine) return { heading: m.offline_heading(), detail: m.offline_detail() };
		return { heading: m.error_heading(), detail: m.error_detail() };
	});
</script>

<svelte:head>
	<title>{text.heading} | {m.app_name()}</title>
</svelte:head>

<PublicPage heading={text.heading} detail={text.detail}>
	{#if notFound}
		<a class="button-solid" href={resolve('/(app)')}>{m.go_home()}</a>
	{:else}
		<button type="button" class="button-solid" onclick={() => location.reload()}>
			{m.try_again()}
		</button>
	{/if}
</PublicPage>
