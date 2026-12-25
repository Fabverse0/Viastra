<script lang="ts">
	import { createTask } from '#lib/api/tasks.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';

	let {
		dueDate = null,
		milestoneId = null,
		label
	}: { dueDate?: string | null; milestoneId?: string | null; label: string } = $props();

	const id = $props.id();
	const action = new Action();
	let title = $state('');
	guardUnsaved(() => title.trim() !== '');

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const sent = title;
		const added = await action.run(() => createTask({ title: sent.trim(), dueDate, milestoneId }));
		// Keeps what was typed meanwhile.
		if (added && title === sent) title = '';
	}
</script>

<form onsubmit={add} class="mt-3">
	<label for={id} class="block text-caption font-semibold">{label}</label>
	<div class="mt-1 flex gap-2">
		<input {id} class="field" bind:value={title} required maxlength="200" autocomplete="off" />
		<button class="button shrink-0" aria-disabled={action.pending}>{m.task_add()}</button>
	</div>
	<ErrorNote error={action.error} />
</form>
