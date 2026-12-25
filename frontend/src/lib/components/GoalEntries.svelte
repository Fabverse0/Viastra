<script lang="ts">
	import { untrack } from 'svelte';
	import { createGoalEntry, listGoalEntries, type Goal, type GoalEntry } from '#lib/api/goals.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { newEntry, type EntryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryFields from './EntryFields.svelte';
	import EntryRow from './EntryRow.svelte';
	import ErrorNote from './ErrorNote.svelte';
	import PagedList from './PagedList.svelte';

	let { goal, today }: { goal: Goal; today: string } = $props();

	const id = $props.id();
	const empty = (): EntryForm => ({ value: null, note: '', date: today });
	const action = new Action();
	let form = $state(untrack(empty));
	let saved = $state(false);
	let archived = $state(false);

	const typed = $derived(form.value !== null || form.note.trim() !== '');
	const loggable = $derived(
		goal.archivedAt === null && (goal.status === 'active' || goal.status === 'paused')
	);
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
		saved = false;
		saved = await action.run(() => createGoalEntry(goal.id, newEntry(form)));
		if (saved) form = empty();
	}
</script>

{#snippet list(archived: boolean, empty: string)}
	<PagedList load={load(archived)} {empty}>
		{#snippet row(entry: GoalEntry)}
			<EntryRow {entry} unit={goal.unit} {today} />
		{/snippet}
	</PagedList>
{/snippet}

<section class="mt-8" aria-labelledby={id}>
	<h2 {id} class="text-lg font-semibold">{m.entries_heading()}</h2>
	{#if loggable}
		<form onsubmit={add} class="mt-3">
			<fieldset disabled={action.pending} class="min-w-0">
				<EntryFields bind:form unit={goal.unit} {today} />
			</fieldset>
			<button class="button mt-4 aria-disabled:opacity-60" aria-disabled={action.pending}>
				{action.pending ? m.saving() : m.entry_add()}
			</button>
			<p role="status" class="mt-2">{saved && !typed ? m.saved() : ''}</p>
			<ErrorNote error={action.error} />
		</form>
	{/if}
	{@render list(false, m.entries_empty())}
	<label class="choice mt-2">
		<input type="checkbox" bind:checked={archived} />
		{m.show_archive()}
	</label>
	<!-- Below the list instead of in its place, so that nothing typed in a row is lost. -->
	{#if archived}
		{@render list(true, m.archive_empty())}
	{/if}
</section>
