<script lang="ts">
	import { checkHealth } from '#lib/api/health.js';
	import { m } from '#lib/paraglide/messages.js';

	const labels = {
		ok: { label: m.status_ok, detail: m.status_ok_detail },
		degraded: { label: m.status_degraded, detail: m.status_degraded_detail },
		unreachable: { label: m.status_unreachable, detail: m.status_unreachable_detail }
	} as const;

	let health = $state.raw(checkHealth());
</script>

<h2 class="font-semibold">{m.status_heading()}</h2>
<div role="status" class="mt-2 mb-4 min-h-24">
	{#await health}
		<p class="text-muted-foreground">{m.status_loading()}</p>
	{:then result}
		<p class={['text-2xl font-semibold', result !== 'ok' && 'text-destructive']}>
			{labels[result].label()}
		</p>
		<p class="mt-2 text-muted-foreground">{labels[result].detail()}</p>
	{/await}
</div>
<button type="button" class="button" onclick={() => (health = checkHealth())}>
	{m.check_again()}
</button>
