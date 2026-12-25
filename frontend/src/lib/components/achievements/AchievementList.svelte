<script lang="ts">
	import { listAchievements, type Achievement } from '#lib/api/achievements.js';
	import type { Area } from '#lib/api/areas.js';
	import { filterQuery, filterSearch, type ListFilters } from '#lib/achievements/filters.js';
	import { groupByYear } from '#lib/achievements/groups.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import type { Loaded } from '#lib/data/resource.svelte.js';
	import { usePages } from '#lib/notes/pagination.js';
	import { m } from '#lib/paraglide/messages.js';
	import AchievementRow from './AchievementRow.svelte';

	let {
		filters,
		areas,
		add,
		clear,
		onyears
	}: {
		/** Put the list in a {#key}, so that it starts over for other filters. */
		filters: ListFilters;
		areas: Area[];
		add: () => void;
		clear: () => void;
		/** Tells which years have something, as far as the list was opened. */
		onyears: (years: string[]) => void;
	} = $props();

	const { resource, more } = usePages(
		async (cursor, signal) => {
			const page = await listAchievements({ ...filterQuery(filters), cursor }, { signal });
			onyears(page.achievements.map(({ date }) => date.slice(0, 4)));
			return page;
		},
		(page) => page.achievements
	);

	function accept(answer: Achievement) {
		if (!resource.data) return;
		const items = resource.data.items.map((item) => (item.id === answer.id ? answer : item));
		resource.data = { ...resource.data, items };
	}
</script>

<div class="min-h-64" aria-busy={resource.loading}>
	<Loadable {resource}>
		{#snippet children({ items, hasMore }: Loaded<typeof resource>)}
			{#each groupByYear(items) as group (group.year)}
				<section class="card mb-3.5">
					<h2 class="mb-2 text-group tabular-nums">{group.year}</h2>
					<ul>
						{#each group.items as achievement (achievement.id)}
							<AchievementRow
								{achievement}
								area={areas.find(({ id }) => id === achievement.areaId)}
								{accept}
							/>
						{/each}
					</ul>
				</section>
			{:else}
				<div class="card" role="status">
					{#if filterSearch(filters)}
						<EmptyState
							text={filters.view === 'archived' && !filters.year && !filters.area
								? m.archive_empty()
								: m.achievement_none()}
						>
							<button type="button" class="button" onclick={clear}>
								{m.achievement_filter_clear()}
							</button>
						</EmptyState>
					{:else}
						<EmptyState text={m.achievement_empty()}>
							<button type="button" class="button" onclick={add}>{m.achievement_add()}</button>
						</EmptyState>
					{/if}
				</div>
			{/each}
			{#if hasMore}
				<button type="button" class="button" aria-disabled={resource.loading} onclick={more}>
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
