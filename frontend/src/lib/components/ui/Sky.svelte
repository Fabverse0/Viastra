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
		background: linear-gradient(165deg, #f1dccd 0, #f1e9dc 46%, #f1f0ec 100%);
	}
	.day {
		background: linear-gradient(165deg, #d3deea 0, #e4e9ec 48%, #f2f1ec 100%);
	}
	.night {
		background: linear-gradient(165deg, #d5d0e3 0, #dfdce8 45%, #eeebec 100%);
	}
</style>
