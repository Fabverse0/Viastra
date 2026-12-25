<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import type { Task } from '#lib/api/tasks.js';
	import ShowMore from '#lib/components/ShowMore.svelte';
	import TaskLine from '#lib/components/TaskLine.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import type { DayItem } from '#lib/tasks/day.js';
	import { groupByArea, pairShort } from '#lib/tasks/groups.js';
	import { Places, settling } from '#lib/tasks/settling.svelte.js';

	let {
		items,
		date,
		areas,
		areaOf
	}: {
		items: DayItem[];
		date: string;
		areas: Area[];
		areaOf: (task: Task) => Area | undefined;
	} = $props();

	const { slide } = settling;
	const isOpen = ({ task, status }: DayItem) => status === 'open' || settling.has(task.id);
	const places = new Places();
	const ordered = $derived(places.keep(items, ({ task }) => task.id, settling.has));
	const groups = $derived(groupByArea(ordered, areas, areaOf, isOpen));
	const half = $derived(pairShort(groups));
	/** On a very full day every area shows less, so that the rest of the page stays in reach. */
	const limit = $derived(items.length > 12 ? 3 : 6);
</script>

<div class="@container">
	<div class="grid gap-2.5 md:gap-3.5 @min-[21rem]:grid-cols-2">
		{#each groups as { area, items }, index (area?.id ?? '')}
			<div
				class={[
					'card bg-paper-strong!',
					half[index] ? '@min-[21rem]:px-4.5!' : '@min-[21rem]:col-span-2'
				]}
			>
				<h3 class="mb-1"><AreaLabel {area} /></h3>
				<ShowMore {items} {limit}>
					{#snippet children(shown: DayItem[])}
						<ul>
							{#each shown as item (item.task.id)}
								<li animate:slide>
									<TaskLine {item} color={area?.color} today={date} showDue={false} skippable />
								</li>
							{/each}
						</ul>
					{/snippet}
				</ShowMore>
			</div>
		{/each}
	</div>
</div>
