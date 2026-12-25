<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import type { VisionItem } from '#lib/api/manifesting.js';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { areaLabel } from '#lib/goals/describe.js';
	import { plainText } from '#lib/markdown/plain.js';
	import Picture from './Picture.svelte';

	let {
		item,
		area,
		first,
		order
	}: {
		item: VisionItem;
		area?: Area;
		/** The first one is the largest. */
		first: boolean;
		/** Buttons that change its place. */
		order?: Snippet;
	} = $props();

	const words = $derived(plainText(item.description));
</script>

<li class={['tile', first && 'first']}>
	{#if item.imageUrl !== null}
		<div class="picture"><Picture src={item.imageUrl} /></div>
	{/if}
	<div class="words">
		<div class={item.imageUrl === null ? 'my-auto' : ''}>
			<h2
				class={[
					'line-clamp-6',
					first ? 'text-goal' : item.imageUrl === null ? 'text-group' : 'text-task'
				]}
			>
				<a class="link" href={resolve('/(app)/vision/board/[id]', { id: item.id })}>
					{item.title}
				</a>
			</h2>
			{#if item.imageUrl === null && words}
				<p class="mt-2 line-clamp-5 wrap-anywhere text-ink-soft">{words}</p>
			{/if}
		</div>
		{#if area}
			<p class="area">
				<AreaIcon {area} size="1rem" />
				<span class="min-w-0 wrap-anywhere">{areaLabel(area)}</span>
			</p>
		{/if}
		{#if order}<div class="relative z-1 mt-3 flex gap-2">{@render order()}</div>{/if}
	</div>
</li>

<style>
	.tile {
		position: relative;
		display: flex;
		flex-direction: column;
		min-width: 0;
		overflow: hidden;
		border-radius: var(--radius-card);
		background: var(--color-paper);
		box-shadow: var(--shadow-card);
	}
	.picture {
		aspect-ratio: 4 / 5;
	}
	.words {
		display: flex;
		flex: 1;
		flex-direction: column;
		padding: 0.875rem;
		overflow-wrap: anywhere;
	}
	.area {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		padding-top: 0.5rem;
		color: var(--color-ink-soft);
		font-size: 0.875rem;
		font-weight: 550;
	}
	/* The whole tile opens the item, while a screen reader only hears the title. */
	.link::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-card);
	}
	.link:focus-visible {
		outline: none;
	}
	.link:focus-visible::after {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: -3px;
	}
	.first {
		grid-column: span 2;
	}
	.first .picture {
		aspect-ratio: 4 / 3;
	}
	.first .words {
		padding: 1.125rem 1.25rem;
	}
	@media (width >= 48rem) {
		.words {
			padding: 1.125rem;
		}
		.first {
			grid-row: span 2;
		}
		.first .picture {
			flex: 1;
			min-height: 20rem;
			aspect-ratio: auto;
		}
		.first .words {
			flex: none;
			padding: 1.375rem 1.5rem;
		}
	}
	@media (hover: hover) and (pointer: fine) {
		.tile:hover .link {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>
