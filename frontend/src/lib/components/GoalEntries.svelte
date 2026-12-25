<script lang="ts">
	import { untrack } from 'svelte';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import {
		createGoalEntry,
		listGoalEntries,
		patchGoalEntry,
		type Goal,
		type GoalEntry
	} from '#lib/api/goals.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { describeAmount, isOpen } from '#lib/goals/describe.js';
	import { newEntry, type EntryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import EntryFields from './EntryFields.svelte';
	import EntryRow from './EntryRow.svelte';
	import ErrorNote from './ErrorNote.svelte';
	import PagedList from './PagedList.svelte';
	import Dialog from './ui/Dialog.svelte';

	let { goal, today }: { goal: Goal; today: string } = $props();

	const id = $props.id();
	const empty = (): EntryForm => ({ value: null, note: '', date: today });
	const action = new Action();
	let form = $state(untrack(empty));
	let adding = $state(false);
	let archived = $state(false);

	const typed = $derived(form.value !== null || form.note.trim() !== '');
	const loggable = $derived(goal.archivedAt === null && isOpen(goal));
	guardUnsaved(() => typed);

	// An untouched form follows the day, for an app that stays open overnight.
	$effect(() => {
		const date = today;
		untrack(() => {
			if (!typed) form.date = date;
		});
	});

	function load(archived: boolean) {
		return async (cursor: string | undefined, signal: AbortSignal) => {
			const query = { archived, limit: 20, cursor };
			const { entries, nextCursor } = await listGoalEntries(goal.id, query, { signal });
			return { items: entries, nextCursor };
		};
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		let added: GoalEntry | undefined;
		const saved = await action.run(async () => {
			added = await createGoalEntry(goal.id, newEntry(form));
		});
		if (!saved || !added) return;
		const { id: entryId, value } = added;
		form = empty();
		adding = false;
		toast.show({
			text: m.entry_saved({ amount: describeAmount(value, goal.unit) }),
			undo: async () => {
				await patchGoalEntry(entryId, { archived: true });
				await refreshAll();
			}
		});
	}
</script>

{#snippet list(archived: boolean, empty: string)}
	<PagedList load={load(archived)} {empty}>
		{#snippet row(entry: GoalEntry)}
			<EntryRow {entry} unit={goal.unit} {today} />
		{/snippet}
	</PagedList>
{/snippet}

<section class="card" aria-labelledby={id}>
	<div class="mb-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
		<h2 {id} class="text-heading">{m.entries_heading()}</h2>
		{#if loggable}
			<button type="button" class="button-solid" onclick={() => (adding = true)}>
				<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
				{m.entry_new()}
			</button>
		{/if}
	</div>
	{@render list(false, m.entries_empty())}
	<label class="choice mt-2">
		<input type="checkbox" bind:checked={archived} />
		{m.show_archive()}
	</label>
	{#if archived}
		{@render list(true, m.archive_empty())}
	{/if}
</section>

<Dialog bind:open={adding} title={m.entry_new()}>
	<form onsubmit={add}>
		<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
			<EntryFields bind:form unit={goal.unit} {today} />
		</fieldset>
		<button
			class="button-solid mt-5 w-full aria-disabled:opacity-60"
			aria-disabled={action.pending}
		>
			{action.pending ? m.saving() : m.entry_add()}
		</button>
		<ErrorNote error={action.error} />
	</form>
</Dialog>
