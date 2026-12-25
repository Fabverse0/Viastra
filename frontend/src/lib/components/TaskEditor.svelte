<script lang="ts">
	import { untrack } from 'svelte';
	import type { Area } from '#lib/api/areas.js';
	import { patchTask, type Task } from '#lib/api/tasks.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { taskChanges, taskForm } from '#lib/tasks/form.js';
	import { parseRule } from '#lib/tasks/recurrence.js';
	import ErrorNote from './ErrorNote.svelte';
	import TaskFields from './TaskFields.svelte';

	let { task, areas, today }: { task: Task; areas: Area[]; today: string } = $props();

	const action = new Action();
	// What the form started from. Changes are measured against it, so that a field that was
	// changed on another device meanwhile is not set back.
	let original = $state.raw(untrack(() => task));
	let form = $state(untrack(() => taskForm(task, today)));
	let saved = $state(false);

	const changed = $derived(Object.keys(taskChanges(original, form)).length > 0);
	const customRule = $derived(
		original.recurrenceRule !== null && !parseRule(original.recurrenceRule)
			? original.recurrenceRule
			: null
	);
	guardUnsaved(() => changed);

	function load(from: Task) {
		original = from;
		form = taskForm(from, today);
	}

	// Follows changes from elsewhere for as long as nothing was typed here.
	$effect(() => {
		const latest = task;
		untrack(() => {
			if (latest !== original && !changed) load(latest);
		});
	});

	async function save(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await action.run(async () =>
			load(await patchTask(task.id, taskChanges(original, form)))
		);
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
		disabled={action.pending}
		onclick={() => setArchived(false)}
	>
		{m.task_restore()}
	</button>
{:else}
	<form onsubmit={save} class="mt-4">
		<fieldset disabled={action.pending} class="min-w-0">
			<TaskFields bind:form {areas} linked={original.milestoneId !== null} {customRule} />
			<div class="mt-4 flex flex-wrap gap-2">
				<button class="button" disabled={!changed}>
					{action.pending ? m.saving() : m.save()}
				</button>
				<button type="button" class="button" onclick={() => setArchived(true)}>
					{m.task_archive()}
				</button>
			</div>
		</fieldset>
		<p role="status" class="mt-2">{saved && !changed ? m.saved() : ''}</p>
	</form>
{/if}
<ErrorNote error={action.error} />
