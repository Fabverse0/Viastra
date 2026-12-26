<script lang="ts">
	import { weekdayName } from '#lib/dates.js';

	let { center = false }: { center?: boolean } = $props();
</script>

<!-- Every day says its own name to a screen reader. -->
<div class={{ center }} aria-hidden="true">
	{#each { length: 7 }, index}
		<span class={{ sunday: index === 6 }}>{weekdayName(index).slice(0, 3)}</span>
	{/each}
</div>

<style>
	div {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		padding-block: 0.25rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	span {
		padding: 0 0.5625rem 0.25rem;
	}
	.center span {
		padding-inline: 0;
		text-align: center;
	}
	.sunday {
		color: var(--color-holiday);
	}
</style>
