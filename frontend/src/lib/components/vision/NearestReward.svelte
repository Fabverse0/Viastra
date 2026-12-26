<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Goal } from '#lib/api/goals.js';
	import type { Wish } from '#lib/api/manifesting.js';
	import Ring from '#lib/components/ui/Ring.svelte';
	import { describeProgress } from '#lib/goals/describe.js';
	import { formatNumber } from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';

	let { wish, goal }: { wish: Wish; goal: Goal } = $props();
</script>

<section class="card grid items-center gap-x-9 gap-y-5 md:grid-cols-[auto_minmax(0,1fr)]">
	<div class="grid justify-items-center max-md:row-start-2">
		<Ring progress={goal.progress} label={describeProgress(goal)} />
	</div>
	<div class="min-w-0">
		<h2 class="text-caption font-semibold text-ink-soft">{m.wish_nearest()}</h2>
		<p class="mt-1 text-goal wrap-anywhere">
			<a
				class="underline-offset-4 pointer-fine:hover:underline"
				href={resolve('/(app)/vision/wishlist/[id]', { id: wish.id })}
			>
				{wish.title}
			</a>
		</p>
		{#if wish.estimatedPrice !== null}
			<p class="mt-1 text-ink-soft tabular-nums">
				{m.wish_price_about({ price: formatNumber(wish.estimatedPrice) })}
			</p>
		{/if}
		<a
			class="mt-1 inline-flex min-h-11 items-center wrap-anywhere underline underline-offset-4"
			href={resolve('/(app)/goals/[id]', { id: goal.id })}
		>
			{m.wish_nearest_goal({ goal: goal.title })}
		</a>
	</div>
</section>
