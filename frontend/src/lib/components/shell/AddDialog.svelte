<script lang="ts">
	import { resolve } from '$app/paths';
	import { createInboxItem, patchInboxItem } from '#lib/api/inbox.js';
	import { patchTask, type Task } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import QuickTask from '#lib/components/QuickTask.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action, refreshAll, type Resource } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import type { AddKind } from './add.js';
	import type { Attention } from './attention.js';

	let {
		open = $bindable(false),
		kind = $bindable('task'),
		attention
	}: { open?: boolean; kind?: AddKind; attention: Resource<Attention> } = $props();

	const id = $props.id();
	const action = new Action();
	// Both stay when the dialog closes, so that a wrong tap does not lose anything.
	let title = $state('');
	let thought = $state('');
	guardUnsaved(() => title.trim() !== '' || thought.trim() !== '', { keptInApp: true });

	function added(task: Task) {
		// Something was typed meanwhile.
		if (title === '') open = false;
		toast.show({
			text: m.shell_task_added({ title: task.title }),
			undo: async () => {
				await patchTask(task.id, { archived: true });
				await refreshAll();
			}
		});
	}

	async function capture(event: SubmitEvent) {
		event.preventDefault();
		const sent = thought;
		let created: string | undefined;
		const saved = await action.run(async () => {
			created = (await createInboxItem({ content: sent })).id;
		});
		if (!saved || !created) return;
		const item = created;
		// Keeps what was typed meanwhile.
		if (thought === sent) {
			thought = '';
			open = false;
		}
		toast.show({
			text: m.shell_captured(),
			undo: async () => {
				await patchInboxItem(item, { archived: true });
				await refreshAll();
			}
		});
	}
</script>

<Dialog bind:open title={kind === 'task' ? m.shell_add_task() : m.shell_capture()}>
	{#snippet children(close)}
		<Tabs
			items={[
				{ value: 'task', label: m.shell_kind_task() },
				{ value: 'inbox', label: m.shell_kind_inbox() }
			]}
			value={kind}
			label={m.shell_kind()}
			size="small"
			fill
			onchange={(chosen: AddKind) => (kind = chosen)}
		/>
		{#if kind === 'task'}
			{#if attention.data}
				<div data-autofocus>
					<QuickTask
						dueDate={attention.data.date}
						label={m.shell_task_today()}
						bind:title
						keptInApp
						onadded={added}
					/>
				</div>
				<p role="status" class="mt-3 text-caption text-ink-soft">
					{m.shell_open_today({ count: attention.data.openToday })}
				</p>
			{:else}
				<div class="min-h-24 py-3">
					<ErrorNote error={attention.error} onretry={() => void attention.reload()} />
					{#if attention.error === undefined}<p role="status">{m.loading()}</p>{/if}
				</div>
			{/if}
		{:else}
			<form onsubmit={capture} class="mt-3">
				<label for={id} class="block text-sm font-semibold">{m.shell_thought()}</label>
				<textarea
					{id}
					data-autofocus
					class="field mt-1"
					rows="4"
					required
					maxlength="10000"
					bind:value={thought}></textarea>
				<div class="mt-3 flex flex-wrap items-center gap-2">
					<button class="button-solid" disabled={action.pending || thought.trim() === ''}>
						{m.shell_save_inbox()}
					</button>
					<a class="button-quiet" href={resolve('/(app)/inbox')} onclick={close}>
						{m.shell_open_inbox()}
					</a>
				</div>
				<ErrorNote error={action.error} />
			</form>
		{/if}
	{/snippet}
</Dialog>
