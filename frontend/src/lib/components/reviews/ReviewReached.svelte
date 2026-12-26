<script lang="ts">
	import { resolve } from '$app/paths';
	import type { ReviewSummary } from '#lib/api/reviews.js';
	import ShowMore from '#lib/components/ShowMore.svelte';
	import { formatDayOfYear } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { reachedLists } from '#lib/reviews/summary.js';

	let { summary }: { summary: ReviewSummary } = $props();

	const lists = $derived(reachedLists(summary));
	const groups = $derived(
		[
			{
				label: m.nav_achievements(),
				list: lists.achievements,
				href: (id: string) => resolve('/(app)/achievements/[id]', { id })
			},
			{
				label: m.review_goals_done(),
				list: lists.goals,
				href: (id: string) => resolve('/(app)/goals/[id]', { id })
			},
			{ label: m.review_milestones_done(), list: lists.milestones, href: undefined },
			{
				label: m.review_wishes(),
				list: lists.wishes,
				href: (id: string) => resolve('/(app)/vision/wishlist/[id]', { id })
			}
		].filter(({ list }) => list.items.length + list.more > 0)
	);
</script>

{#if groups.length > 0}
	<section class="card">
		<h2 class="text-heading">{m.review_reached()}</h2>
		{#each groups as { label, list, href } (label)}
			<h3 class="mt-3 text-caption text-muted-foreground">{label}</h3>
			<ShowMore items={list.items} limit={5}>
				{#snippet children(items: typeof list.items)}
					<ul>
						{#each items as item (item.id)}
							<li class="flex items-baseline gap-3">
								{#if href}
									<!-- eslint-disable svelte/no-navigation-without-resolve -->
									<a
										class="min-w-0 flex-1 py-2.5 font-medium wrap-anywhere underline-offset-4 hover:underline"
										href={href(item.id)}
									>
										{item.title}
									</a>
									<!-- eslint-enable svelte/no-navigation-without-resolve -->
								{:else}
									<span class="min-w-0 flex-1 py-2.5 font-medium wrap-anywhere">{item.title}</span>
								{/if}
								{#if item.date}
									<span class="shrink-0 text-caption text-muted-foreground">
										{formatDayOfYear(item.date)}
									</span>
								{/if}
							</li>
						{/each}
					</ul>
				{/snippet}
			</ShowMore>
			{#if list.more > 0}
				<p class="text-caption text-muted-foreground">{m.review_more({ count: list.more })}</p>
			{/if}
		{/each}
	</section>
{/if}
