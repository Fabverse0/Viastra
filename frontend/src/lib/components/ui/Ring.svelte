<script lang="ts">
	import type { Snippet } from 'svelte';
	import { ringArcs, type RingSegment } from '#lib/ui/ring.js';

	let {
		progress,
		segments = [],
		label,
		compact = false,
		children
	}: {
		/** 0 to 100, or null when there is nothing to measure yet. */
		progress: number | null;
		/** One for each milestone, in order. */
		segments?: RingSegment[];
		/** Says the progress in words, such as "3 dari 8 bab selesai". */
		label: string;
		/** A small ring for a list, without segments and without a number. */
		compact?: boolean;
		/** What stands in the middle. The percentage when it is left out. */
		children?: Snippet;
	} = $props();

	const RADIUS = 84;
	const LENGTH = 2 * Math.PI * RADIUS;
	const arcs = $derived(ringArcs(progress, compact ? [] : segments));
	const cap = $derived(compact || segments.length > 10 ? 'butt' : 'round');
</script>

<div class={['goal-ring', compact && 'compact']} role="img" aria-label={label}>
	<svg viewBox="0 0 200 200" aria-hidden="true">
		<g transform="rotate(-90 100 100)">
			{#each arcs as { from, to, tone }, index (index)}
				<circle
					class={tone}
					cx="100"
					cy="100"
					r={RADIUS}
					fill="none"
					stroke-width={compact ? 26 : 17}
					stroke-linecap={cap}
					stroke-dasharray="{(to - from) * LENGTH} {LENGTH}"
					stroke-dashoffset={-from * LENGTH}
				/>
			{/each}
		</g>
	</svg>
	{#if !compact}
		<div class="middle">
			{#if children}
				{@render children()}
			{:else if progress !== null}
				<b>{Math.round(progress)}%</b>
			{/if}
		</div>
	{/if}
</div>

<style>
	.goal-ring {
		position: relative;
		flex: none;
		width: 13.25rem;
		max-width: 100%;
	}
	.compact {
		width: 2.875rem;
	}
	svg {
		display: block;
		width: 100%;
	}
	.track {
		stroke: var(--color-track);
	}
	.done {
		stroke: var(--color-ink);
	}
	.current {
		stroke: var(--color-signal);
	}
	.middle {
		position: absolute;
		inset: 0;
		display: grid;
		align-content: center;
		justify-items: center;
		padding: 2rem;
		text-align: center;
		font-variant-numeric: tabular-nums;
	}
	b {
		font-size: 3.25rem;
		font-weight: 750;
		line-height: 1;
		letter-spacing: -0.045em;
	}
	@media (width >= 48rem) {
		.goal-ring:not(.compact) {
			width: 14.75rem;
		}
	}
</style>
