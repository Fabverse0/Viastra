<script lang="ts">
	import {
		createMilestone,
		patchMilestone,
		reorderMilestones,
		type GoalDetail,
		type Milestone,
		type PatchMilestoneInput
	} from '#lib/api/goals.js';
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
	let announcement = $state('');
	guardUnsaved(() => form.title.trim() !== '');

	// Holds the answer to a change until the goal is loaded again, which may fail.
	let milestones = $derived(goal.milestones);
	const editable = $derived(goal.archivedAt === null);
	const current = $derived(milestones.filter(({ archivedAt }) => archivedAt === null));
	const old = $derived(milestones.filter(({ archivedAt }) => archivedAt !== null));

	function send(milestoneId: string) {
		return async (changes: PatchMilestoneInput) => {
			const answer = await patchMilestone(milestoneId, changes);
			milestones = milestones.map((one) => (one.id === milestoneId ? answer : one));
			return answer;
		};
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await addAction.run(async () => {
			const added = await createMilestone(goal.id, newMilestone(form));
			milestones = [...milestones, added];
		});
		if (saved) form = empty();
	}

	async function move({ id: milestoneId, title }: Milestone, places: number) {
		const ids = current.map((milestone) => milestone.id);
		const order = moved(ids, milestoneId, places);
		if (order.join() === ids.join()) return;
		announcement = '';
		const succeeded = await orderAction.run(async () => {
			await reorderMilestones(goal.id, order);
			milestones = [
				...current.toSorted((one, other) => order.indexOf(one.id) - order.indexOf(other.id)),
				...old
			];
		});
		if (succeeded) {
			const position = order.indexOf(milestoneId) + 1;
			announcement = m.milestone_moved({ title, position, total: order.length });
		}
	}
</script>

{#snippet moveButton(milestone: Milestone, places: number, label: string, atEnd: boolean)}
	<button
		type="button"
		class="button aria-disabled:opacity-60"
		aria-disabled={orderAction.pending || atEnd}
		aria-label={label}
		onclick={() => void move(milestone, places)}
	>
		<span aria-hidden="true">{places < 0 ? '↑' : '↓'}</span>
	</button>
{/snippet}

<section class="mt-8" aria-labelledby={id}>
	<h2 {id} class="text-lg font-semibold">{m.milestones_heading()}</h2>
	<p role="status" class="sr-only">{announcement}</p>
	<ErrorNote error={orderAction.error} />
	<ul class="mt-2">
		{#each current as milestone, index (milestone.id)}
			<MilestoneRow {milestone} {editable} send={send(milestone.id)}>
				{#snippet order()}
					{#if editable && current.length > 1}
						{const { title } = $derived(milestone)}
						{@render moveButton(milestone, -1, m.milestone_up({ title }), index === 0)}
						{@render moveButton(
							milestone,
							1,
							m.milestone_down({ title }),
							index === current.length - 1
						)}
					{/if}
				{/snippet}
			</MilestoneRow>
		{:else}
			<li class="py-3 text-muted-foreground">{m.milestones_empty()}</li>
		{/each}
	</ul>
	<label class="choice mt-2">
		<input type="checkbox" bind:checked={archived} />
		{m.show_archive()}
	</label>
	<!-- Below the list instead of in its place, so that nothing typed in a row is lost. -->
	{#if archived}
		<ul>
			{#each old as milestone (milestone.id)}
				<MilestoneRow {milestone} {editable} send={send(milestone.id)} />
			{:else}
				<li class="py-3 text-muted-foreground">{m.archive_empty()}</li>
			{/each}
		</ul>
	{/if}
	{#if editable}
		<details class="mt-2">
			<summary class="min-h-11 py-2 font-semibold">{m.milestone_new()}</summary>
			<form onsubmit={add} class="pb-4">
				<fieldset disabled={addAction.pending} class="min-w-0">
					<MilestoneFields bind:form />
				</fieldset>
				<button class="button mt-4 aria-disabled:opacity-60" aria-disabled={addAction.pending}>
					{addAction.pending ? m.saving() : m.milestone_add()}
				</button>
				<p role="status" class="mt-2">{saved && form.title === '' ? m.saved() : ''}</p>
				<ErrorNote error={addAction.error} />
			</form>
		</details>
	{/if}
</section>
