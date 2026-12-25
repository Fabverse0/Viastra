<script lang="ts">
	import { createTask, type Task } from '#lib/api/tasks.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';

	const localAction = new Action();
	let {
		dueDate = null,
		milestoneId = null,
		label,
		title = $bindable(''),
		keptInApp = false,
		action = localAction,
		onadded
	}: {
		dueDate?: string | null;
		milestoneId?: string | null;
		label: string;
		/** Bind it to keep what was typed when this form goes away. */
		title?: string;
		/** The parent keeps the title on every page, and asks about it when the app is left. */
		keptInApp?: boolean;
		action?: Action;
		onadded?: (task: Task) => void;
	} = $props();

	const id = $props.id();
	guardUnsaved(() => !keptInApp && title.trim() !== '');

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const sent = title;
		await action.run(
			() => createTask({ title: sent.trim(), dueDate, milestoneId }),
			(task) => {
				if (title === sent) title = '';
				onadded?.(task);
			}
		);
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
