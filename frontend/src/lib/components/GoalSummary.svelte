<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import type { Goal, Milestone, PatchGoalInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeProgress, isOpen } from '#lib/goals/describe.js';
	import { percentChanges, percentForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import GoalRing from './GoalRing.svelte';
	import GoalStatus from './GoalStatus.svelte';
	import AreaLabel from './ui/AreaLabel.svelte';

	let {
		goal,
		milestones,
		area,
		today,
		send
	}: {
		goal: Goal;
		milestones: Milestone[];
		area?: Pick<Area, 'name' | 'icon' | 'color'>;
		today: string;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchGoalInput) => Promise<Goal>;
	} = $props();

	const id = $props.id();
	const action = new Action();
	const running = $derived(isOpen(goal) && goal.archivedAt === null);
	const byHand = $derived(running && goal.progressType === 'manual');
	const percent = useDraft(() => goal, percentForm, percentChanges);
	guardUnsaved(() => byHand && percent.changed);

	function savePercent(event: SubmitEvent) {
		event.preventDefault();
		if (percent.changed) void percent.save(action, send);
	}
</script>

{#snippet change(label: string, changes: PatchGoalInput, look = 'button')}
	<button
		type="button"
		class={[look, 'aria-disabled:opacity-60']}
		aria-disabled={action.pending}
		onclick={() => void action.run(() => send(changes))}
	>
		{label}
	</button>
{/snippet}

<!-- The heading takes the focus when the button that was used goes away. -->
<section class="card text-center" aria-labelledby="{id}-heading">
	<h2 id="{id}-heading" class="sr-only">{m.goal_status_heading()}</h2>
	<div class="flex flex-wrap items-center justify-center gap-x-3 gap-y-1">
		<AreaLabel {area} />
		<span class="text-ink-soft">
			{m.goal_period({
				start: formatShortDay(goal.startDate),
				end: formatShortDay(goal.endDate)
			})}
		</span>
	</div>
	<div class="my-5 grid justify-items-center"><GoalRing {goal} {milestones} /></div>
	<div role="status">
		<GoalStatus {goal} {today} />
		{#if goal.progressType === 'target'}
			<p class="mt-1 wrap-anywhere text-ink-soft">{describeProgress(goal)}</p>
		{/if}
	</div>

	{#if byHand}
		<form onsubmit={savePercent} class="mt-5 text-start">
			<label for={id} class="mb-1.5 block text-sm font-semibold">{m.goal_manual_label()}</label>
			<div class="flex gap-2">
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

	{#if running && goal.progress === 100}
		<p class="mt-5 text-balance">{m.goal_ready()}</p>
	{:else if goal.archivedAt !== null}
		<p class="mt-5">{m.goal_archived()}</p>
	{/if}
	<div class="mt-5 flex flex-wrap justify-center gap-2">
		{#if goal.archivedAt !== null}
			{@render change(m.restore(), { archived: false })}
		{:else if running}
			{#if goal.status === 'paused'}
				{@render change(m.goal_resume(), { status: 'active' })}
			{/if}
			{@render change(
				m.goal_complete(),
				{ status: 'completed' },
				goal.progress === 100 ? 'button-solid' : 'button'
			)}
		{:else}
			{@render change(m.goal_reopen(), { status: 'active' })}
		{/if}
	</div>
	<ErrorNote error={action.error} />
</section>
