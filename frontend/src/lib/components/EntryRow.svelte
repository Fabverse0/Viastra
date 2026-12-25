<script lang="ts">
	import { patchGoalEntry, type GoalEntry } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeAmount } from '#lib/goals/describe.js';
	import { entryChanges, entryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryFields from './EntryFields.svelte';
	import ErrorNote from './ErrorNote.svelte';

	let { entry, unit, today }: { entry: GoalEntry; unit: string; today: string } = $props();

	const action = new Action();
	const draft = useDraft(() => entry, entryForm, entryChanges);
	let editing = $state(false);
	guardUnsaved(() => draft.changed);

	const label = $derived(
		m.entry_label({
			amount: describeAmount(entry.value, unit),
			date: formatShortDay(entry.date)
		})
	);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (await draft.save(action, (changes) => patchGoalEntry(entry.id, changes))) editing = false;
	}
</script>

<li class="border-b py-3">
	<p>{label}</p>
	{#if entry.note}
		<p class="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">{entry.note}</p>
	{/if}
	<div class="mt-1 flex flex-wrap items-start gap-2">
		{#if entry.archivedAt === null}
			<details class="min-w-0 flex-1 open:basis-full" bind:open={editing}>
				<summary class="min-h-11 py-2">
					{m.edit()}<span class="sr-only">: {label}</span>
				</summary>
				<form onsubmit={save} class="pb-3">
					<fieldset disabled={action.pending} class="min-w-0">
						<EntryFields bind:form={draft.form} {unit} {today} />
						<button class="button mt-4" disabled={!draft.changed}>{m.save()}</button>
					</fieldset>
				</form>
			</details>
		{/if}
		<button
			type="button"
			class="button"
			disabled={action.pending}
			onclick={() =>
				void action.run(() => patchGoalEntry(entry.id, { archived: entry.archivedAt === null }))}
		>
			{entry.archivedAt === null ? m.archive() : m.restore()}<span class="sr-only">: {label}</span>
		</button>
	</div>
	<ErrorNote error={action.error} />
</li>
