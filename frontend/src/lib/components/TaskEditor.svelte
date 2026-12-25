<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { patchTask, type Task } from '#lib/api/tasks.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { movedStart, taskChanges, taskForm } from '#lib/tasks/form.js';
	import { parseRule } from '#lib/tasks/recurrence.js';
	import ErrorNote from './ErrorNote.svelte';
	import TaskFields from './TaskFields.svelte';

	let {
		task,
		areas,
		archivedAreas,
		today
	}: { task: Task; areas: Area[]; archivedAreas: Area[]; today: string } = $props();

	const action = new Action();
	const draft = useDraft(
		() => task,
		(stored) => taskForm(stored, today),
		(stored, form) => taskChanges(stored, form, today)
	);
	let saved = $state(false);
	guardUnsaved(() => draft.changed);

	const customRule = $derived(
		draft.stored.recurrenceRule !== null && !parseRule(draft.stored.recurrenceRule)
			? draft.stored.recurrenceRule
			: null
	);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed || action.pending) return;
		saved = false;
		saved = await draft.save(action, (changes) => patchTask(task.id, changes));
	}

	function setArchived(archived: boolean) {
		void action.run(() => patchTask(task.id, { archived }));
	}
</script>

{#if task.archivedAt !== null}
	<p class="mt-4">{m.task_archived()}</p>
	<button
		type="button"
		class="button mt-2"
		aria-disabled={action.pending}
		onclick={() => setArchived(false)}
	>
		{m.restore()}
	</button>
{:else}
	<form onsubmit={save} class="mt-4">
		<TaskFields
			bind:form={draft.form}
			{areas}
			archivedArea={archivedAreas.find(({ id }) => id === draft.stored.areaId)}
			linked={draft.stored.milestoneId !== null}
			{customRule}
			movedStart={movedStart(draft.stored, draft.form, today)}
		/>
		<div class="mt-4 flex flex-wrap gap-2">
			<button class="button" aria-disabled={action.pending || !draft.changed}>
				{action.pending ? m.saving() : m.save()}
			</button>
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => setArchived(true)}
			>
				{m.archive()}
			</button>
		</div>
		<p role="status" class="mt-2">{saved && !draft.changed ? m.saved() : ''}</p>
	</form>
{/if}
<ErrorNote error={action.error} />
