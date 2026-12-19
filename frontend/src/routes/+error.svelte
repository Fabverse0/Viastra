<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';

	const notFound = $derived(page.status === 404);
	const heading = $derived(notFound ? m.not_found_heading() : m.error_heading());
</script>

<svelte:head>
	<title>{heading} | {m.app_name()}</title>
</svelte:head>

<main class="max-w-xl px-6 py-10">
	<h1 class="text-4xl font-semibold">{heading}</h1>
	<p class="mt-2 mb-6 text-muted-foreground">
		{notFound ? m.not_found_detail() : m.error_detail()}
	</p>
	{#if notFound}
		<a class="button" href={resolve('/(app)')}>{m.go_home()}</a>
	{:else}
		<button type="button" class="button" onclick={() => location.reload()}>
			{m.try_again()}
		</button>
	{/if}
</main>
