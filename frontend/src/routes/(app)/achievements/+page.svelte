<script lang="ts">
	import { SvelteSet } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		filterSearch,
		noFilters,
		readFilters,
		yearOptions,
		type AchievementView,
		type ListFilters
	} from '#lib/achievements/filters.js';
	import { viewLabels } from '#lib/achievements/labels.js';
	import { useToday } from '#lib/achievements/today.svelte.js';
	import AchievementList from '#lib/components/achievements/AchievementList.svelte';
	import NewAchievement from '#lib/components/achievements/NewAchievement.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const today = useToday(() => data.user.timeZone);
	const filters = $derived(readFilters(page.url.searchParams));
	const search = $derived(filterSearch(filters));
	const areas = useResource((signal) => listAllAreas({ signal }));
	const years = new SvelteSet<string>();
	let adding = $state(false);

	function show(changes: Partial<ListFilters>) {
		const next = filterSearch({ ...filters, ...changes });
		// The path is resolved; the rule does not look inside a template.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/achievements')}${next}`, { replace: true, reset: false });
	}

	function remember(seen: string[]) {
		for (const year of seen) years.add(year);
	}

	function clear() {
		show(noFilters);
		document.getElementById('achievement-view')?.focus();
	}
</script>

<PageHeader title={m.nav_achievements()}>
	{#snippet actions()}
		<NewAchievement
			bind:open={adding}
			areas={areas.data ?? []}
			today={today.date}
			userId={data.user.id}
		/>
	{/snippet}
	{#snippet tabs()}<SectionTabs section="timeline" value="achievements" />{/snippet}
</PageHeader>

<div class="mb-3.5 grid grid-cols-2 gap-3 md:max-w-3xl md:grid-cols-[2fr_1fr_1.5fr]">
	<label class="min-w-0 text-sm font-semibold max-md:col-span-2">
		{m.tasks_filter_status()}
		<select
			id="achievement-view"
			class="field mt-1"
			value={filters.view}
			onchange={(event) => show({ view: event.currentTarget.value as AchievementView })}
		>
			{#each Object.entries(viewLabels) as [value, label] (value)}
				<option {value}>{label()}</option>
			{/each}
		</select>
	</label>
	<label class="min-w-0 text-sm font-semibold">
		{m.achievement_year()}
		<select
			class="field mt-1"
			value={filters.year}
			onchange={(event) => show({ year: event.currentTarget.value })}
		>
			<option value="">{m.achievement_filter_all()}</option>
			{#each yearOptions(today.date.slice(0, 4), [...years, filters.year]) as year (year)}
				<option value={year}>{year}</option>
			{/each}
		</select>
	</label>
	<label class="min-w-0 text-sm font-semibold">
		{m.task_area()}
		<select
			class="field mt-1"
			value={filters.area}
			onchange={(event) => show({ area: event.currentTarget.value })}
		>
			<option value="">{m.achievement_filter_all()}</option>
			{#each areas.data ?? [] as area (area.id)}
				<option value={area.id}>{areaLabel(area)}</option>
			{/each}
		</select>
	</label>
</div>
<ErrorNote error={areas.error} stale={areas.data !== undefined} onretry={areas.reload} />
{#key search}
	<AchievementList
		{filters}
		areas={areas.data ?? []}
		add={() => (adding = true)}
		{clear}
		onyears={remember}
	/>
{/key}
