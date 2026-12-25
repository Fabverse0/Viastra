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

<div class="card max-w-184 bg-paper-strong!">
	{#if task.archivedAt !== null}
		<p>{m.task_archived()}</p>
		<button
			type="button"
			class="button mt-4"
			aria-disabled={action.pending}
			onclick={() => setArchived(false)}
		>
			{m.restore()}
		</button>
	{:else}
		<form onsubmit={save}>
			<TaskFields
				bind:form={draft.form}
				{areas}
				archivedArea={archivedAreas.find(({ id }) => id === draft.stored.areaId)}
				linked={draft.stored.milestoneId !== null}
				{customRule}
				movedStart={movedStart(draft.stored, draft.form, today)}
			/>
			<div class="mt-5 flex flex-wrap items-center gap-2">
				<button class="button-solid max-md:flex-1" aria-disabled={action.pending || !draft.changed}>
					{action.pending ? m.saving() : m.save()}
				</button>
				<button
					type="button"
					class="button-quiet"
					aria-disabled={action.pending}
					onclick={() => setArchived(true)}
				>
					{m.archive()}
				</button>
				<p role="status" class="text-caption text-muted-foreground">
					{saved && !draft.changed ? m.saved() : ''}
				</p>
			</div>
		</form>
	{/if}
	<ErrorNote error={action.error} />
</div>
