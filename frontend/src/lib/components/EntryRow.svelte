<script lang="ts">
	import { patchGoalEntry, type GoalEntry, type PatchGoalEntryInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeAmount } from '#lib/goals/describe.js';
	import { closeDetails } from '#lib/goals/details.js';
	import { entryChanges, entryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryFields from './EntryFields.svelte';
	import ErrorNote from './ErrorNote.svelte';

	let { entry, unit, today }: { entry: GoalEntry; unit: string; today: string } = $props();

	const action = new Action();
	// Holds the answer to a change until the list is loaded again, which may fail.
	let current = $derived(entry);
	const draft = useDraft(() => current, entryForm, entryChanges);
	let editor = $state<HTMLDetailsElement>();
	guardUnsaved(() => draft.changed);

	const archived = $derived(current.archivedAt !== null);
	const label = $derived(
		m.entry_label({
			amount: describeAmount(current.value, unit),
			date: formatShortDay(current.date)
		})
	);

	async function send(changes: PatchGoalEntryInput) {
		return (current = await patchGoalEntry(entry.id, changes));
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (draft.changed && (await draft.save(action, send))) closeDetails(editor);
	}

	function toggleArchived() {
		if (!archived && draft.changed && !confirm(m.goal_archive_unsaved())) return;
		void action.run(() => send({ archived: !archived }));
	}
</script>

<li class="border-b py-3">
	<p>{label}</p>
	{#if current.note}
		<p class="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">{current.note}</p>
	{/if}
	<div class="mt-1 flex flex-wrap items-start gap-2">
		{#if !archived}
			<details class="min-w-0 flex-1 open:basis-full" bind:this={editor}>
				<summary class="min-h-11 py-2">
					{m.edit()}<span class="sr-only">: {label}</span>
				</summary>
				<form onsubmit={save} class="pb-3">
					<fieldset disabled={action.pending} class="min-w-0">
						<EntryFields bind:form={draft.form} {unit} {today} />
					</fieldset>
					<button
						class="button mt-4 aria-disabled:opacity-60"
						aria-disabled={action.pending || !draft.changed}
					>
						{m.save()}
					</button>
				</form>
			</details>
		{/if}
		<button
			type="button"
			class="button aria-disabled:opacity-60"
			aria-disabled={action.pending}
			onclick={toggleArchived}
		>
			{archived ? m.restore() : m.archive()}<span class="sr-only">: {label}</span>
		</button>
	</div>
	<ErrorNote error={action.error} />
</li>
