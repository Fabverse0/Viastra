<script lang="ts">
	import { resolve } from '$app/paths';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getGoal } from '#lib/api/goals.js';
	import GoalEditor from '#lib/components/GoalEditor.svelte';
	import GoalEntries from '#lib/components/GoalEntries.svelte';
	import GoalMilestones from '#lib/components/GoalMilestones.svelte';
	import GoalSummary from '#lib/components/GoalSummary.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();

	const detail = useResource(async (signal) => {
		const [goal, { areas }, { date }] = await Promise.all([
			getGoal(params.id, { signal }),
			listAreas({}, { signal }),
			getTodayLog({ signal })
		]);
		return { goal, areas, today: date };
	});
</script>

<div class="max-w-2xl">
	<a
		class="inline-flex min-h-11 items-center underline underline-offset-4"
		href={resolve('/(app)/goals')}
	>
		{m.goal_back()}
	</a>
	<PageTitle title={detail.data?.goal.title ?? m.goal_detail_title()} />
	<Loadable resource={detail}>
		{#snippet children({ goal, areas, today }: Loaded<typeof detail>)}
			{#key goal.id}
				<GoalSummary {goal} areaName={areas.find(({ id }) => id === goal.areaId)?.name} />
				{#if goal.description}
					<p class="mt-4 wrap-anywhere whitespace-pre-wrap">{goal.description}</p>
				{/if}
				{#if goal.archivedAt === null}
					<details class="mt-4">
						<summary class="min-h-11 py-2 font-semibold">{m.goal_edit()}</summary>
						<GoalEditor {goal} {areas} />
					</details>
				{/if}
				{#if goal.progressType === 'target'}
					<GoalEntries {goal} {today} />
				{/if}
				<GoalMilestones {goal} />
			{/key}
		{/snippet}
	</Loadable>
</div>
