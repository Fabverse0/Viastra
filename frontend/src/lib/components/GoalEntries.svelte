<script lang="ts">
	import { untrack } from 'svelte';
	import { createGoalEntry, listGoalEntries, type Goal } from '#lib/api/goals.js';
	import { collectPages } from '#lib/data/pages.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { newEntry, type EntryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryFields from './EntryFields.svelte';
	import EntryRow from './EntryRow.svelte';
	import ErrorNote from './ErrorNote.svelte';
	import Loadable from './Loadable.svelte';

	let { goal, today }: { goal: Goal; today: string } = $props();

	const id = $props.id();
	const empty = (): EntryForm => ({ value: null, note: '', date: today });
	const action = new Action();
	let form = $state(untrack(empty));
	let saved = $state(false);
	let archived = $state(false);
	let pages = $state(1);
	guardUnsaved(() => form.value !== null || form.note.trim() !== '');

	const goalId = $derived(goal.id);
	const loggable = $derived(
		goal.archivedAt === null && (goal.status === 'active' || goal.status === 'paused')
	);
	const entries = useResource((signal) => {
		const query = { archived, limit: 20 };
		return collectPages(
			pages,
			(cursor) => listGoalEntries(goalId, { ...query, cursor }, { signal }),
			(page) => page.entries
		);
	});

	async function add(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await action.run(() => createGoalEntry(goal.id, newEntry(form)));
		if (saved) form = empty();
	}
</script>

<section class="mt-8" aria-labelledby={id}>
	<h2 {id} class="text-lg font-semibold">{m.entries_heading()}</h2>
	{#if loggable}
		<form onsubmit={add} class="mt-3">
			<fieldset disabled={action.pending} class="min-w-0">
				<EntryFields bind:form unit={goal.unit} {today} />
				<button class="button mt-4">{action.pending ? m.saving() : m.entry_add()}</button>
			</fieldset>
			<p role="status" class="mt-2">{saved && form.value === null ? m.saved() : ''}</p>
			<ErrorNote error={action.error} />
		</form>
	{/if}
	<Loadable resource={entries}>
		{#snippet children({ items, hasMore }: Loaded<typeof entries>)}
			<ul>
				{#each items as entry (entry.id)}
					<EntryRow {entry} unit={goal.unit} {today} />
				{:else}
					<li class="py-3 text-muted-foreground">
						{archived ? m.archive_empty() : m.entries_empty()}
					</li>
				{/each}
			</ul>
			{#if hasMore}
				<button
					type="button"
					class="button mt-4"
					disabled={entries.loading}
					onclick={() => pages++}
				>
					{m.load_more()}
				</button>
			{/if}
		{/snippet}
	</Loadable>
	<label class="choice mt-2">
		<input type="checkbox" bind:checked={archived} onchange={() => (pages = 1)} />
		{m.show_archive()}
	</label>
</section>
