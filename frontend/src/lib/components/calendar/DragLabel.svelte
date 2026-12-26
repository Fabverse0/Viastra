<script lang="ts">
	import { getBoard } from '#lib/calendar/board.js';

	const { drag } = getBoard();
	const active = $derived(drag.active);
	// Over the hours the block itself shows where it would be.
	const isShown = $derived(active?.mode === 'move' && typeof active.slot?.start !== 'number');
</script>

{#if active && isShown}
	<p
		class={{ nowhere: !active.slot }}
		style:transform="translate({active.x + 12}px, {active.y + 10}px)"
	>
		{active.source.title}
	</p>
{/if}

<style>
	p {
		position: fixed;
		z-index: 40;
		top: 0;
		left: 0;
		max-width: 15rem;
		padding: 0.4375rem 0.75rem;
		border-radius: var(--radius-chip);
		background: var(--color-ink);
		color: var(--color-on-ink);
		font-size: 0.875rem;
		font-weight: 600;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		pointer-events: none;
	}
	.nowhere {
		opacity: 0.6;
	}
</style>
