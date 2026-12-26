<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import type { GoalStatus } from '#lib/api/goals.js';
	import type { ReviewYearGoals } from '#lib/api/reviews.js';
	import { statusLabels } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { yearGoalsByArea } from '#lib/reviews/summary.js';
	import ReviewGoals from './ReviewGoals.svelte';

	let { goals, areas, past }: { goals: ReviewYearGoals; areas: Area[]; past: boolean } = $props();

	const counts = $derived(
		(['completed', 'active', 'paused', 'cancelled'] satisfies GoalStatus[])
			.filter((status) => goals.statuses[status] > 0)
			.map((status) =>
				m.review_year_status({ status: statusLabels[status](), count: goals.statuses[status] })
			)
			.join(', ')
	);
</script>

{#if goals.count > 0}
	<p class="mt-1">{counts}</p>
	{#if past}<p class="text-caption text-muted-foreground">{m.review_goals_now()}</p>{/if}
	<ReviewGoals groups={yearGoalsByArea(goals.items)} {areas} />
{/if}
{#if goals.count > goals.items.length}
	<p class="mt-2 text-caption text-muted-foreground">
		{m.review_year_limited({ shown: goals.items.length, count: goals.count })}
	</p>
{/if}
{#if goals.archivedCount > 0}
	<p class="mt-2 text-caption text-muted-foreground">
		{m.review_year_archived({ count: goals.archivedCount })}
	</p>
{/if}
