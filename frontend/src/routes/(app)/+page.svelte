<script lang="ts">
	import { checkHealth } from '#lib/api/health.js';
	import SignOutButton from '#lib/components/SignOutButton.svelte';
	import { m } from '#lib/paraglide/messages.js';

	const labels = {
		ok: { label: m.status_ok, detail: m.status_ok_detail },
		degraded: { label: m.status_degraded, detail: m.status_degraded_detail },
		unreachable: { label: m.status_unreachable, detail: m.status_unreachable_detail }
	} as const;

	let health = $state.raw(checkHealth());
</script>

<svelte:head>
	<title>{m.page_title()}</title>
</svelte:head>

<main class="max-w-xl px-6 py-10">
	<h1 class="text-base">{m.status_heading()}</h1>
	<div role="status" class="mt-2 mb-6 min-h-24">
		{#await health}
			<p class="text-muted-foreground">{m.status_loading()}</p>
		{:then result}
			<p class={['text-4xl font-semibold', result !== 'ok' && 'text-destructive']}>
				{labels[result].label()}
			</p>
			<p class="mt-2 text-muted-foreground">{labels[result].detail()}</p>
		{/await}
	</div>
	<button type="button" class="button" onclick={() => (health = checkHealth())}>
		{m.check_again()}
	</button>
	<div class="mt-10">
		<SignOutButton everywhere />
	</div>
</main>
