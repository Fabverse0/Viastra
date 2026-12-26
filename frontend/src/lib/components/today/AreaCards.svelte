<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import type { Task } from '#lib/api/tasks.js';
	import ShowMore from '#lib/components/ShowMore.svelte';
	import TaskLine from '#lib/components/TaskLine.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { dayItemKey, dayWords, type DayItem } from '#lib/tasks/day.js';
	import { groupByArea, pairShort } from '#lib/tasks/groups.js';
	import { Places, settling } from '#lib/tasks/settling.svelte.js';

	let {
		items,
		date,
		areas,
		areaOf,
		isWaiting
	}: {
		items: DayItem[];
		date: string;
		areas: Area[];
		areaOf: (task: Task) => Area | undefined;
		/** Whether the area of a task is still being loaded. */
		isWaiting: (task: Task) => boolean;
	} = $props();

	const { slide } = settling;
	const isOpen = (item: DayItem) => item.status === 'open' || settling.has(dayItemKey(item));
	const places = new Places();
	const ordered = $derived(places.keep(items, dayItemKey, settling.has));
	// Below the others and not under "no area", so that the cards above keep their place.
	const groups = $derived([
		...groupByArea(
			ordered.filter(({ task }) => !isWaiting(task)),
			areas,
			areaOf,
			isOpen
		).map((group) => ({ ...group, waiting: false })),
		...groupByArea(
			ordered.filter(({ task }) => isWaiting(task)),
			[],
			() => undefined,
			isOpen
		).map((group) => ({ ...group, waiting: true }))
	]);
	const half = $derived(pairShort(groups));
	/** On a very full day every area shows less, so that the rest of the page stays in reach. */
	const limit = $derived(items.length > 12 ? 3 : 6);
</script>

<div class="@container">
	<div class="grid gap-2.5 md:gap-3.5 @min-[21rem]:grid-cols-2">
		{#each groups as { area, items, waiting }, index (waiting ? 'waiting' : (area?.id ?? ''))}
			<div
				class={[
					'card bg-paper-strong!',
					half[index] ? '@min-[21rem]:px-4.5!' : '@min-[21rem]:col-span-2'
				]}
			>
				<h3 class="mb-1">
					{#if waiting}
						<span class="font-semibold text-muted-foreground">{m.loading()}</span>
					{:else}
						<AreaLabel {area} />
					{/if}
				</h3>
				<ShowMore {items} {limit}>
					{#snippet children(shown: DayItem[])}
						<ul>
							{#each shown as item (dayItemKey(item))}
								<li animate:slide>
									<TaskLine
										{item}
										color={area?.color}
										today={date}
										showDue={false}
										details={dayWords(item, date)}
										skippable
									/>
								</li>
							{/each}
						</ul>
					{/snippet}
				</ShowMore>
			</div>
		{/each}
	</div>
</div>
