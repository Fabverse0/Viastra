<script lang="ts">
	import { untrack } from 'svelte';
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import { patchGoalEntry, type GoalEntry, type PatchGoalEntryInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { keepWhile } from '#lib/data/kept.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeAmount } from '#lib/goals/describe.js';
	import { entryChanges, entryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import EntryFields from './EntryFields.svelte';
	import ErrorNote from './ErrorNote.svelte';
	import Dialog from './ui/Dialog.svelte';

	let { entry, unit, today }: { entry: GoalEntry; unit: string; today: string } = $props();

	const action = new Action();
	// Holds the answer to a change until the list is loaded again, which may fail.
	let current = $derived(entry);
	const draft = useDraft(() => current, entryForm, entryChanges);
	let editing = $state(false);

	const archived = $derived(current.archivedAt !== null);
	guardUnsaved(() => draft.changed);
	keepWhile(
		untrack(() => entry.id),
		() => draft.changed && !archived
	);
	const amount = $derived(describeAmount(current.value, unit));
	const label = $derived(m.entry_label({ amount, date: formatShortDay(current.date) }));

	async function send(changes: PatchGoalEntryInput) {
		return (current = await patchGoalEntry(entry.id, changes));
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (draft.changed && (await draft.save(action, send))) editing = false;
	}

	async function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		const { id } = entry;
		const title = label;
		if (!(await action.run(() => send({ archived: true })))) return;
		editing = false;
		toast.show({
			text: m.goal_put_away({ title }),
			undo: async () => {
				await patchGoalEntry(id, { archived: false });
				await refreshAll();
			}
		});
	}
</script>

<li class="py-1.5">
	<div class="flex items-center gap-3">
		<div class="min-w-0 flex-1">
			<p class="text-task wrap-anywhere tabular-nums">{amount}</p>
			<p class="text-caption text-ink-soft">{formatShortDay(current.date)}</p>
			{#if current.note}
				<p class="mt-0.5 text-caption wrap-anywhere whitespace-pre-wrap text-ink-soft">
					{current.note}
				</p>
			{/if}
		</div>
		{#if archived}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => void action.run(() => send({ archived: false }))}
			>
				{m.restore()}<span class="sr-only">: {label}</span>
			</button>
		{:else}
			<button
				type="button"
				class="icon-button"
				aria-label="{m.edit()}: {label}"
				onclick={() => (editing = true)}
			>
				<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
			</button>
		{/if}
	</div>
	{#if !editing}<ErrorNote error={action.error} />{/if}
	<Dialog bind:open={editing} title={m.entry_edit()}>
		<form onsubmit={save}>
			<fieldset disabled={action.pending} class="min-w-0">
				<EntryFields bind:form={draft.form} {unit} {today} />
			</fieldset>
			<div class="mt-5 flex flex-wrap gap-2">
				<button class="button-solid flex-1" aria-disabled={action.pending || !draft.changed}>
					{m.save()}
				</button>
				<button type="button" class="button" aria-disabled={action.pending} onclick={archive}>
					{m.archive()}
				</button>
			</div>
		</form>
		<ErrorNote error={action.error} />
	</Dialog>
</li>
