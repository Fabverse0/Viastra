<script lang="ts">
	import { resolve } from '$app/paths';
	import { listTimeline, type TimelineItem } from '#lib/api/timeline.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import type { Loaded } from '#lib/data/resource.svelte.js';
	import { formatDay } from '#lib/dates.js';
	import { moods } from '#lib/moods.js';
	import { focusAfterRetry } from '#lib/notes/focus.svelte.js';
	import { usePages } from '#lib/notes/pagination.js';
	import { m } from '#lib/paraglide/messages.js';
	import { clock, groupEvents } from '#lib/timeline/events.js';

	let {
		from,
		to,
		timeZone,
		reset
	}: { from: string; to: string; timeZone: string; reset: () => void } = $props();
	const { resource, more } = usePages(
		(cursor, signal) =>
			listTimeline({ from: from || undefined, to: to || undefined, cursor }, { signal }),
		(p) => p.items
	);
	const labels = {
		'task.completed': m.timeline_task,
		'note.created': m.timeline_note,
		'mood.recorded': m.timeline_mood,
		'goal.completed': m.timeline_goal,
		'milestone.completed': m.timeline_milestone,
		'achievement.created': m.timeline_achievement,
		'wishlist.fulfilled': m.timeline_wish
	};

	function href({ entityType: type, entityId: id, entityDate, day }: TimelineItem) {
		switch (type) {
			case 'note':
				return resolve('/(app)/notes/[id]', { id });
			case 'task':
				return resolve('/(app)/tasks/[id]', { id });
			case 'goal':
				return resolve('/(app)/goals/[id]', { id });
			case 'daily_log':
				return resolve('/(app)/log/[date]', { date: entityDate ?? day });
			case 'milestone':
				return resolve('/(app)/timeline/[type]/[id]', { type, id: day + '_' + id });
			default:
				return resolve('/(app)/timeline/[type]/[id]', { type, id });
		}
	}
</script>

<div class="min-h-64 min-w-0" tabindex="-1" {@attach focusAfterRetry(resource)}>
	<Loadable {resource}>
		{#snippet children({ items, hasMore }: Loaded<typeof resource>)}
			{#each groupEvents(items) as { day, events } (day)}
				<section class="card mb-3.5">
					<h2 class="mb-3 text-group">
						<time datetime={day}>{formatDay(day)}</time>
					</h2>
					<ol>
						{#each events as item (item.id)}
							<li>
								<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
								<a class="event" href={href(item)} id={'entry-' + item.id}>
									<time class="text-sm text-ink-soft tabular-nums" datetime={item.occurredAt}>
										{clock(item.occurredAt, timeZone)}
									</time>
									<span class="marker" aria-hidden="true">
										{#if item.mood}<span class="bar" style:height={6 + item.mood * 4 + 'px'}></span>
										{:else}<span class="dot"></span>{/if}
									</span>
									<span class="min-w-0 wrap-anywhere">
										<span class="block text-sm text-ink-soft">{labels[item.type]()}</span>
										<span class="font-semibold">
											{item.mood ? moods[item.mood - 1].label() : item.title}
										</span>
									</span>
								</a>
							</li>
						{/each}
					</ol>
				</section>
			{:else}
				<div class="card" role="status">
					<EmptyState text={from || to ? m.timeline_empty() : m.timeline_start()}>
						{#if from || to}
							<button class="button" onclick={reset}>{m.timeline_reset()}</button>
						{:else}
							<a class="button" href={resolve('/(app)/log')}>{m.timeline_log()}</a>
						{/if}
					</EmptyState>
				</div>
			{/each}
			{#if hasMore}
				<button class="button" aria-disabled={resource.loading} onclick={more}>
					{resource.loading ? m.loading() : m.load_more()}
				</button>
				<!-- The alert at the top of the list is out of sight from here. -->
				{#if resource.error !== undefined}
					<p class="mt-2 text-late">{m.stale_data()}</p>
				{/if}
			{/if}
		{/snippet}
	</Loadable>
</div>

<style>
	.event {
		display: grid;
		grid-template-columns: 3rem 1rem minmax(0, 1fr);
		gap: 0.7rem;
		align-items: center;
		padding-block: 0.65rem;
	}
	.marker {
		position: relative;
		display: grid;
		place-items: center;
		align-self: stretch;
	}
	.marker::before {
		content: '';
		position: absolute;
		inset-block: -0.65rem;
		width: 1px;
		background: var(--color-hairline);
	}
	li:first-child .marker::before {
		top: 50%;
	}
	li:last-child .marker::before {
		bottom: 50%;
	}
	.dot,
	.bar {
		position: relative;
		width: 0.6rem;
		height: 0.6rem;
		border-radius: 4px;
		background: var(--color-ink);
	}
	.bar {
		width: 0.8rem;
	}
	@media (hover: hover) and (pointer: fine) {
		.event:hover .font-semibold {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>
