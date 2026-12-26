<script lang="ts">
	import type { Snippet } from 'svelte';
	import { createSubscriber } from 'svelte/reactivity';
	import { skyPeriod, type SkyPeriod } from '#lib/ui/sky.js';

	let {
		period,
		children
	}: {
		/** Follows the clock of the device when it is left out. */
		period?: SkyPeriod;
		children: Snippet;
	} = $props();

	const everyMinute = createSubscriber((update) => {
		const timer = setInterval(update, 60_000);
		return () => clearInterval(timer);
	});
	const current = $derived.by(() => {
		if (period) return period;
		everyMinute();
		return skyPeriod(new Date().getHours());
	});
</script>

<div class={['card sky', current]}>
	{@render children()}
</div>

<style>
	.morning {
		background: var(--sky-morning);
	}
	.day {
		background: var(--sky-day);
	}
	.night {
		background: var(--sky-night);
	}
</style>
