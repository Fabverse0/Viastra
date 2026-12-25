<script lang="ts">
	import { patchGoal, type Goal, type PatchGoalInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { formatShortDay } from '#lib/dates.js';
	import { statusLabels } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import GoalProgress from './GoalProgress.svelte';

	let { goal, areaName }: { goal: Goal; areaName?: string } = $props();

	const id = $props.id();
	const action = new Action();
	const open = $derived(goal.status === 'active' || goal.status === 'paused');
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
	const percent = useDraft(
		() => goal,
		({ manualProgress }) => ({ value: manualProgress as number | null }),
		({ manualProgress }, { value }) =>
			value === null || value === manualProgress ? {} : { manualProgress: value }
	);

	function change(changes: PatchGoalInput) {
		void action.run(() => patchGoal(goal.id, changes));
	}

	function savePercent(event: SubmitEvent) {
		event.preventDefault();
		void percent.save(action, (changes) => patchGoal(goal.id, changes));
	}
</script>

<p class="mt-1 text-muted-foreground">{details.join(' · ')}</p>
<GoalProgress {goal} />

{#if goal.archivedAt !== null}
	<p class="mt-4">{m.goal_archived()}</p>
	<button
		type="button"
		class="button mt-2"
		disabled={action.pending}
		onclick={() => change({ archived: false })}
	>
		{m.restore()}
	</button>
{:else}
	{#if open && goal.progressType === 'manual'}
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
				/>
				<button class="button" disabled={action.pending || !percent.changed}>{m.save()}</button>
			</div>
		</form>
	{/if}
	<div class="mt-4 flex flex-wrap gap-2">
		{#if open}
			<button
				type="button"
				class="button"
				disabled={action.pending}
				onclick={() => change({ status: 'completed' })}
			>
				{m.goal_complete()}
			</button>
			<button
				type="button"
				class="button"
				disabled={action.pending}
				onclick={() => change({ status: goal.status === 'active' ? 'paused' : 'active' })}
			>
				{goal.status === 'active' ? m.goal_pause() : m.goal_resume()}
			</button>
			<button
				type="button"
				class="button"
				disabled={action.pending}
				onclick={() => change({ status: 'cancelled' })}
			>
				{m.goal_cancel()}
			</button>
		{:else}
			<button
				type="button"
				class="button"
				disabled={action.pending}
				onclick={() => change({ status: 'active' })}
			>
				{m.goal_reopen()}
			</button>
		{/if}
		<button
			type="button"
			class="button"
			disabled={action.pending}
			onclick={() => change({ archived: true })}
		>
			{m.archive()}
		</button>
	</div>
{/if}
<ErrorNote error={action.error} />
