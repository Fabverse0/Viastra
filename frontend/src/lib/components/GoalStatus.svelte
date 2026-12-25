<script lang="ts">
	import type { Goal } from '#lib/api/goals.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeCurrent, statusLabels } from '#lib/goals/describe.js';
	import { forecast, planStatus, timePassed } from '#lib/goals/status.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		goal,
		today,
		brief = false
	}: {
		goal: Goal;
		today: string;
		/** Only the status itself, for a list. A chip on every row would hide the one that matters. */
		brief?: boolean;
	} = $props();

	const plan = $derived(planStatus(goal, today));
	const done = $derived(forecast(goal, today));
	const amount = $derived(describeCurrent(goal));
	const reason = $derived.by(() => {
		if (goal.status !== 'active' || goal.archivedAt !== null) return undefined;
		if (goal.startDate > today) return m.goal_starts({ date: formatShortDay(goal.startDate) });
		if (goal.endDate < today) return m.goal_end_passed();
		if (goal.progress === null) return undefined;
		return m.goal_pace({ percent: goal.progress, time: timePassed(goal, today) });
	});
</script>

{#if plan === 'behind'}
	<span class="chip-late">{m.goal_behind()}</span>
{:else if plan === 'on_track'}
	<span class={brief ? 'text-caption text-ink-soft' : 'chip'}>{m.goal_on_track()}</span>
{:else if goal.status !== 'active' || goal.archivedAt !== null || !brief}
	<span class="chip">{statusLabels[goal.status]()}</span>
{/if}
{#if !brief}
	{#if amount}<p class="mt-2.5 wrap-anywhere text-ink-soft">{amount}</p>{/if}
	{#if reason}<p class="mt-2.5 text-balance text-ink-soft">{reason}</p>{/if}
	{#if done}
		<p class="mt-1 text-balance text-ink-soft">
			{m.goal_forecast({ date: formatShortDay(done) })}
		</p>
	{/if}
{/if}
