<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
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

<main class="max-w-xl px-6 py-10">
	<h1 class="text-4xl font-semibold">{text.heading}</h1>
	<p class="mt-2 mb-6 text-muted-foreground">{text.detail}</p>
	{#if notFound}
		<a class="button" href={resolve('/(app)')}>{m.go_home()}</a>
	{:else}
		<button type="button" class="button" onclick={() => location.reload()}>
			{m.try_again()}
		</button>
	{/if}
</main>
