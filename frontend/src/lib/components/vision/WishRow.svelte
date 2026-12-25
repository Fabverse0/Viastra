<script lang="ts">
	import LockSimpleIcon from 'phosphor-svelte/lib/LockSimpleIcon';
	import { resolve } from '$app/paths';
	import type { Goal } from '#lib/api/goals.js';
	import type { Wish } from '#lib/api/manifesting.js';
	import Ring from '#lib/components/ui/Ring.svelte';
	import Tick from '#lib/components/ui/Tick.svelte';
	import { Action } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { describeWish } from '#lib/vision/describe.js';
	import { wishState } from '#lib/vision/wish.js';
	import { fulfil } from '#lib/vision/fulfil.js';
	import VisionError from './VisionError.svelte';

	let {
		wish,
		goal,
		timeZone,
		accept
	}: {
		wish: Wish;
		/** The goal that opens it, when it is known. */
		goal?: Goal;
		timeZone: string;
		/** Shows the answer to a change. */
		accept: (wish: Wish) => void;
	} = $props();

	const action = new Action();
	const state = $derived(wishState(wish));
</script>

<li class="py-1">
	<div class="flex items-center gap-3">
		<a
			class="group block min-h-14 min-w-0 flex-1 py-2"
			href={resolve('/(app)/vision/wishlist/[id]', { id: wish.id })}
		>
			<span
				class="block text-task wrap-anywhere underline-offset-4 pointer-fine:group-hover:underline"
			>
				{wish.title}
			</span>
			<span class="block text-caption wrap-anywhere text-ink-soft tabular-nums">
				{#if state === 'locked'}
					<LockSimpleIcon weight="bold" class="mr-0.5 inline align-[-0.125em]" aria-hidden="true" />
				{/if}
				{describeWish(wish, goal, timeZone)}
			</span>
		</a>
		{#if state === 'locked'}
			<!-- The words beside it say the same. -->
			<span class="shrink-0" aria-hidden="true">
				<Ring progress={goal?.progress ?? null} label="" compact />
			</span>
		{:else}
			<Tick
				checked={state === 'fulfilled'}
				label={m.wish_fulfil_name({ title: wish.title })}
				onchange={(fulfilled: boolean) => fulfil(action, wish, fulfilled, accept)}
			/>
		{/if}
	</div>
	<VisionError error={action.error} />
</li>
