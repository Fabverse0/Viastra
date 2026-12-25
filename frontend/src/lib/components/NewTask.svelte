<script lang="ts">
	import { untrack } from 'svelte';
	import type { Area } from '#lib/api/areas.js';
	import { createTask } from '#lib/api/tasks.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { emptyTaskForm, newTask, type TaskForm } from '#lib/tasks/form.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import ErrorNote from './ErrorNote.svelte';
	import TaskFields from './TaskFields.svelte';
	import Dialog from './ui/Dialog.svelte';

	let {
		open = $bindable(false),
		areas,
		today,
		dueDate = ''
	}: { open?: boolean; areas: Area[]; today: string; dueDate?: string } = $props();

	const action = new Action();
	const empty = (): TaskForm => ({ ...emptyTaskForm(today), dueDate });
	/** Stays when the dialog closes, so that a wrong tap does not lose what was typed. */
	let form = $state(empty());
	const touched = $derived(form.title.trim() !== '' || form.notes.trim() !== '');
	guardUnsaved(() => touched);

	// A form that was left empty should not still propose yesterday.
	$effect(() => {
		if (!open) return;
		untrack(() => {
			if (!touched) form = empty();
		});
	});

	async function create(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const sent = $state.snapshot(form);
		await action.run(
			() => createTask(newTask(sent)),
			() => {
				toast.show({ text: m.task_created({ title: sent.title.trim() }) });
				// Keeps what was typed meanwhile.
				if (JSON.stringify(form) !== JSON.stringify(sent)) return;
				form = empty();
				open = false;
			}
		);
	}
</script>

<Dialog bind:open title={m.task_new()}>
	<form onsubmit={create} class="mt-2">
		<div data-autofocus><TaskFields bind:form {areas} /></div>
		<ErrorNote error={action.error} />
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.task_create()}
		</button>
	</form>
</Dialog>
