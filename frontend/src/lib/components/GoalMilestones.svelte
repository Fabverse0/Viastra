<script lang="ts">
	import { createMilestone, reorderMilestones, type GoalDetail } from '#lib/api/goals.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { moved, newMilestone, type MilestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import MilestoneFields from './MilestoneFields.svelte';
	import MilestoneRow from './MilestoneRow.svelte';

	let { goal }: { goal: GoalDetail } = $props();

	const id = $props.id();
	const empty = (): MilestoneForm => ({ title: '', dueDate: '', celebrate: false });
	const addAction = new Action();
	const orderAction = new Action();
	let form = $state(empty());
	let saved = $state(false);
	let archived = $state(false);
	guardUnsaved(() => form.title.trim() !== '');

	const editable = $derived(goal.archivedAt === null);
	const current = $derived(goal.milestones.filter(({ archivedAt }) => archivedAt === null));
	const shown = $derived(
		archived ? goal.milestones.filter(({ archivedAt }) => archivedAt !== null) : current
	);

	async function add(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await addAction.run(() => createMilestone(goal.id, newMilestone(form)));
		if (saved) form = empty();
	}

	function move(milestoneId: string, places: number) {
		const ids = current.map((milestone) => milestone.id);
		void orderAction.run(() => reorderMilestones(goal.id, moved(ids, milestoneId, places)));
	}
</script>

<section class="mt-8" aria-labelledby={id}>
	<h2 {id} class="text-lg font-semibold">{m.milestones_heading()}</h2>
	<ErrorNote error={orderAction.error} />
	<ul class="mt-2">
		{#each shown as milestone, index (milestone.id)}
			<MilestoneRow {milestone} {editable}>
				{#snippet order()}
					{#if editable && current.length > 1}
						<button
							type="button"
							class="button"
							disabled={orderAction.pending || index === 0}
							aria-label={m.milestone_up({ title: milestone.title })}
							onclick={() => move(milestone.id, -1)}
						>
							<span aria-hidden="true">↑</span>
						</button>
						<button
							type="button"
							class="button"
							disabled={orderAction.pending || index === current.length - 1}
							aria-label={m.milestone_down({ title: milestone.title })}
							onclick={() => move(milestone.id, 1)}
						>
							<span aria-hidden="true">↓</span>
						</button>
					{/if}
				{/snippet}
			</MilestoneRow>
		{:else}
			<li class="py-3 text-muted-foreground">
				{archived ? m.archive_empty() : m.milestones_empty()}
			</li>
		{/each}
	</ul>
	<label class="choice mt-2">
		<input type="checkbox" bind:checked={archived} />
		{m.show_archive()}
	</label>
	{#if editable}
		<details class="mt-2">
			<summary class="min-h-11 py-2 font-semibold">{m.milestone_new()}</summary>
			<form onsubmit={add} class="pb-4">
				<fieldset disabled={addAction.pending} class="min-w-0">
					<MilestoneFields bind:form />
					<button class="button mt-4">
						{addAction.pending ? m.saving() : m.milestone_add()}
					</button>
				</fieldset>
				<p role="status" class="mt-2">{saved && form.title === '' ? m.saved() : ''}</p>
				<ErrorNote error={addAction.error} />
			</form>
		</details>
	{/if}
</section>
