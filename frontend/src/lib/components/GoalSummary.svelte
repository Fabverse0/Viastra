<script lang="ts">
	import type { Goal, PatchGoalInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { statusLabels } from '#lib/goals/describe.js';
	import { percentChanges, percentForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import GoalProgress from './GoalProgress.svelte';

	let {
		goal,
		areaName,
		send
	}: {
		goal: Goal;
		areaName?: string;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchGoalInput) => Promise<Goal>;
	} = $props();

	const id = $props.id();
	const action = new Action();
	const open = $derived(goal.status === 'active' || goal.status === 'paused');
	const byHand = $derived(open && goal.archivedAt === null && goal.progressType === 'manual');
	const details = $derived(
		[
			statusLabels[goal.status](),
			areaName,
			m.goal_period({
				start: formatShortDay(goal.startDate),
				end: formatShortDay(goal.endDate)
			})
		].filter((detail) => detail !== undefined)
	);
	const percent = useDraft(() => goal, percentForm, percentChanges);
	guardUnsaved(() => byHand && percent.changed);

	function savePercent(event: SubmitEvent) {
		event.preventDefault();
		if (percent.changed) void percent.save(action, send);
	}
</script>

{#snippet change(label: string, changes: PatchGoalInput)}
	<button
		type="button"
		class="button aria-disabled:opacity-60"
		aria-disabled={action.pending}
		onclick={() => void action.run(() => send(changes))}
	>
		{label}
	</button>
{/snippet}

<!-- The heading takes the focus when the button that was used goes away. -->
<section aria-labelledby="{id}-heading">
	<h2 id="{id}-heading" class="sr-only">{m.goal_status_heading()}</h2>
	<p role="status" class="mt-1 text-muted-foreground">{details.join(' · ')}</p>
	<GoalProgress {goal} />

	{#if byHand}
		<form onsubmit={savePercent} class="mt-4">
			<label for={id}>{m.goal_manual_label()}</label>
			<div class="flex max-w-xs gap-2">
				<input
					{id}
					type="number"
					inputmode="numeric"
					class="field"
					bind:value={percent.form.value}
					min="0"
					max="100"
					step="1"
					required
					readonly={action.pending}
				/>
				<button
					class="button aria-disabled:opacity-60"
					aria-disabled={action.pending || !percent.changed}
				>
					{m.save()}
				</button>
			</div>
		</form>
	{/if}

	{#if goal.archivedAt !== null}
		<p class="mt-4">{m.goal_archived()}</p>
		<div class="mt-2">{@render change(m.restore(), { archived: false })}</div>
	{:else}
		{#if open && goal.progress === 100}
			<p class="mt-4">{m.goal_ready()}</p>
		{/if}
		<div class="mt-4 flex flex-wrap gap-2">
			{#if open}
				{@render change(m.goal_complete(), { status: 'completed' })}
				{@render change(
					goal.status === 'active' ? m.goal_pause() : m.goal_resume(),
					goal.status === 'active' ? { status: 'paused' } : { status: 'active' }
				)}
				{@render change(m.goal_cancel(), { status: 'cancelled' })}
			{:else}
				{@render change(m.goal_reopen(), { status: 'active' })}
			{/if}
			{@render change(m.archive(), { archived: true })}
		</div>
	{/if}
	<ErrorNote error={action.error} />
</section>
