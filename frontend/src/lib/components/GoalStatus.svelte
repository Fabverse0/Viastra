<script lang="ts">
	import { page } from '$app/state';
	import type { User } from '#lib/api/auth.js';
	import type { Goal } from '#lib/api/goals.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeCurrent, planLabels, planReason, statusLabels } from '#lib/goals/describe.js';
	import { forecast, planStatus } from '#lib/goals/status.js';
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

	const { timeZone } = $derived(page.data.user as User);
	const plan = $derived(planStatus(goal, today, timeZone));
	const done = $derived(forecast(goal, today));
	const amount = $derived(describeCurrent(goal));
	const reason = $derived(planReason(goal, today, timeZone));
</script>

{#if plan}
	<span class={brief && plan === 'on_track' ? 'text-caption text-ink-soft' : planLabels[plan].chip}>
		{planLabels[plan].label()}
	</span>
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
