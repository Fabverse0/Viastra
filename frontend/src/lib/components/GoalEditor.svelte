<script lang="ts">
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import type { Area } from '#lib/api/areas.js';
	import { patchGoal, type Goal, type PatchGoalInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { isOpen } from '#lib/goals/describe.js';
	import { goalChanges, goalForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import ErrorNote from './ErrorNote.svelte';
	import GoalFields from './GoalFields.svelte';
	import Dialog from './ui/Dialog.svelte';

	let {
		goal,
		areas,
		send
	}: {
		goal: Goal;
		areas: Area[];
		/** Saves changes, and shows the answer. */
		send: (changes: PatchGoalInput) => Promise<Goal>;
	} = $props();

	const action = new Action();
	let open = $state(false);
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(() => goal, goalForm, goalChanges);
	guardUnsaved(() => draft.changed);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed || !(await draft.save(action, send))) return;
		open = false;
		toast.show({ text: m.saved() });
	}

	async function change(changes: PatchGoalInput) {
		if (await action.run(() => send(changes))) open = false;
	}

	async function archive() {
		const { id, title } = goal;
		if (!(await action.run(() => send({ archived: true })))) return;
		open = false;
		toast.show({
			text: m.goal_put_away({ title }),
			undo: async () => {
				await patchGoal(id, { archived: false });
				await refreshAll();
			}
		});
	}
</script>

{#snippet other(label: string, run: () => void)}
	<button
		type="button"
		class="button aria-disabled:opacity-60"
		aria-disabled={action.pending}
		onclick={run}
	>
		{label}
	</button>
{/snippet}

<button type="button" class="button" onclick={() => (open = true)}>
	<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
	{m.goal_edit()}
</button>
<Dialog bind:open title={m.goal_edit()}>
	<form onsubmit={save}>
		<fieldset disabled={action.pending} class="min-w-0">
			<GoalFields bind:form={draft.form} {areas} />
		</fieldset>
		<button
			class="button-solid mt-5 w-full aria-disabled:opacity-60"
			aria-disabled={action.pending || !draft.changed}
		>
			{action.pending ? m.saving() : m.save()}
		</button>
	</form>
	<ErrorNote error={action.error} />
	{#if goal.archivedAt === null}
		<div class="mt-5 flex flex-wrap gap-2 border-t border-hairline pt-5">
			{#if goal.status === 'active'}
				{@render other(m.goal_pause(), () => void change({ status: 'paused' }))}
			{/if}
			{#if isOpen(goal)}
				{@render other(m.goal_cancel(), () => void change({ status: 'cancelled' }))}
			{/if}
			{@render other(m.archive(), () => void archive())}
		</div>
	{/if}
</Dialog>
