<script lang="ts">
	import { resolve } from '$app/paths';
	import { listTimeline, type TimelineItem } from '#lib/api/timeline.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import type { Loaded } from '#lib/data/resource.svelte.js';
	import { formatDay } from '#lib/dates.js';
	import { usePages } from '#lib/notes/pagination.js';
	import { m } from '#lib/paraglide/messages.js';
	import { describe, groupEvents, withTimes } from '#lib/timeline/events.js';
	import CheckIcon from 'phosphor-svelte/lib/CheckIcon';
	import CodeIcon from 'phosphor-svelte/lib/CodeIcon';
	import FlagIcon from 'phosphor-svelte/lib/FlagIcon';
	import GiftIcon from 'phosphor-svelte/lib/GiftIcon';
	import GitCommitIcon from 'phosphor-svelte/lib/GitCommitIcon';
	import NotePencilIcon from 'phosphor-svelte/lib/NotePencilIcon';
	import TargetIcon from 'phosphor-svelte/lib/TargetIcon';
	import TrophyIcon from 'phosphor-svelte/lib/TrophyIcon';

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
	// The mood has no icon: its bar says how the day was.
	const icons = {
		'task.completed': CheckIcon,
		'note.created': NotePencilIcon,
		'mood.recorded': undefined,
		'goal.completed': TargetIcon,
		'milestone.completed': FlagIcon,
		'achievement.created': TrophyIcon,
		'wishlist.fulfilled': GiftIcon,
		'commits.recorded': GitCommitIcon,
		'coding.recorded': CodeIcon
	};

	function href({ entityType: type, entityId: id, entityDate, goalId, day, title }: TimelineItem) {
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
				return goalId ? resolve('/(app)/goals/[id]', { id: goalId }) : resolve('/(app)/goals');
			case 'achievement':
				return resolve('/(app)/achievements/[id]', { id });
			case 'wishlist_item':
				return resolve('/(app)/vision/wishlist/[id]', { id });
			case 'github_repo':
				return `https://github.com/${title}`;
			case 'coding_day':
				return undefined;
		}
	}
</script>

<div class="min-h-64 min-w-0">
	<Loadable {resource}>
		{#snippet children({ items, hasMore }: Loaded<typeof resource>)}
			{#each groupEvents(items) as { day, events } (day)}
				<section class="card mb-3.5">
					<h2 class="mb-3 text-group">
						<time datetime={day}>{formatDay(day)}</time>
					</h2>
					<ol>
						{#each withTimes(events, timeZone) as { item, time, repeated } (item.id)}
							{const Icon = $derived(icons[item.type])}
							{const { label, text } = $derived(describe(item))}
							{const link = $derived(href(item))}
							{const outside = $derived(item.entityType === 'github_repo')}
							<li>
								<svelte:element
									this={link ? 'a' : 'div'}
									class="event"
									href={link}
									target={outside ? '_blank' : undefined}
									rel={outside ? 'noopener noreferrer' : undefined}
									tabindex={link ? undefined : -1}
									id={'entry-' + item.id}
								>
									<time
										class={['text-sm text-ink-soft tabular-nums', { 'sr-only': repeated }]}
										datetime={item.occurredAt}
									>
										{time}
									</time>
									<span class="marker" aria-hidden="true">
										{#if item.mood}<span class="bar" style:height={6 + item.mood * 4 + 'px'}></span>
										{:else if Icon}<span class="icon"><Icon weight="bold" /></span>{/if}
									</span>
									<span class="min-w-0 wrap-anywhere">
										<span class="block text-sm text-ink-soft">{label}</span>
										<span class="font-semibold">{text}</span>
										{#if outside}<span class="sr-only">{m.achievement_link_new_tab()}</span>{/if}
									</span>
								</svelte:element>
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
		grid-template-columns: 3rem 1.75rem minmax(0, 1fr);
		gap: 0.7rem;
		align-items: center;
		padding-block: 0.65rem;
	}
	.marker {
		grid-column: 2;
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
	.icon,
	.bar {
		position: relative;
		background: var(--color-ink);
	}
	.icon {
		display: grid;
		place-items: center;
		width: 1.75rem;
		height: 1.75rem;
		border-radius: 50%;
		background: var(--color-sheet);
		box-shadow: inset 0 0 0 1px var(--color-hairline);
	}
	.bar {
		width: 0.8rem;
		border-radius: 4px;
	}
	@media (hover: hover) and (pointer: fine) {
		a.event:hover .font-semibold {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>
