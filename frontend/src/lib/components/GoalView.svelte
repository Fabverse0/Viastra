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
	import PageTitle from './PageTitle.svelte';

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

<PageTitle title={detail.data?.goal.title ?? m.goal_detail_title()} />
<Loadable resource={detail}>
	{#snippet children({ goal, areas, today }: Loaded<typeof detail>)}
		{const area = $derived(areas.find((one) => one.id === goal.areaId))}
		<GoalSummary {goal} areaName={area && areaLabel(area)} {send} />
		{#if goal.description}
			<p class="mt-4 wrap-anywhere whitespace-pre-wrap">{goal.description}</p>
		{/if}
		<!-- Also for a goal in the archive. It keeps what was typed when the goal is archived, and a
		goal can only be restored once it has an area that is in use. -->
		<details class="mt-4">
			<summary class="min-h-11 py-2 font-semibold">{m.goal_edit()}</summary>
			<GoalEditor {goal} areas={choosableAreas(areas, goal.areaId)} {send} />
		</details>
		{#if goal.progressType === 'target'}
			<GoalEntries {goal} {today} />
		{/if}
		<GoalMilestones {goal} />
	{/snippet}
</Loadable>
