<script lang="ts">
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getGoal, patchGoal, type Goal, type PatchGoalInput } from '#lib/api/goals.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { choosableAreas, listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import GoalEditor from './GoalEditor.svelte';
	import GoalEntries from './GoalEntries.svelte';
	import GoalMilestones from './GoalMilestones.svelte';
	import GoalSummary from './GoalSummary.svelte';
	import Loadable from './Loadable.svelte';
	import PageHeader from './ui/PageHeader.svelte';

	let { id }: { id: string } = $props();

	const detail = useResource(async (signal) => {
		const [goal, areas, { date }] = await Promise.all([
			getGoal(id, { signal }),
			listAllAreas({ signal }),
			getTodayLog({ signal })
		]);
		return { goal, areas, today: date };
	});

	/** Shows the answer right away, because loading the goal again may fail. */
	async function send(changes: PatchGoalInput): Promise<Goal> {
		const answer = await patchGoal(id, changes);
		if (detail.data) detail.data = { ...detail.data, goal: { ...detail.data.goal, ...answer } };
		return answer;
	}
</script>

<PageHeader title={detail.data?.goal.title ?? m.goal_detail_title()}>
	{#snippet actions()}
		{#if detail.data}
			{const { goal, areas } = $derived(detail.data)}
			<!-- Also for a goal in the archive, which can only be restored with an area in use. -->
			<GoalEditor {goal} areas={choosableAreas(areas, goal.areaId)} {send} />
		{/if}
	{/snippet}
</PageHeader>
<Loadable resource={detail}>
	{#snippet children({ goal, areas, today }: Loaded<typeof detail>)}
		{const area = $derived(areas.find((one) => one.id === goal.areaId))}
		<div class="grid items-start gap-3.5 md:grid-cols-12">
			<div class="grid min-w-0 gap-3.5 md:col-span-5">
				<GoalSummary
					{goal}
					milestones={goal.milestones}
					area={area && { ...area, name: areaLabel(area) }}
					{today}
					{send}
				/>
				{#if goal.description}
					<p class="px-2 wrap-anywhere whitespace-pre-wrap text-ink-soft">{goal.description}</p>
				{/if}
			</div>
			<div class="grid min-w-0 gap-3.5 md:col-span-7">
				<GoalMilestones {goal} {today} color={area?.color} />
				{#if goal.progressType === 'target'}
					<GoalEntries {goal} {today} />
				{/if}
			</div>
		</div>
	{/snippet}
</Loadable>
