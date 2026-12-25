<script lang="ts">
	import ArrowDownIcon from 'phosphor-svelte/lib/ArrowDownIcon';
	import ArrowUpIcon from 'phosphor-svelte/lib/ArrowUpIcon';
	import CaretDownIcon from 'phosphor-svelte/lib/CaretDownIcon';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import type { AreaColor } from '#lib/api/areas.js';
	import {
		createMilestone,
		patchMilestone,
		reorderMilestones,
		type GoalDetail,
		type Milestone,
		type PatchMilestoneInput
	} from '#lib/api/goals.js';
	import { watchRows } from '#lib/data/kept.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { movedWithin, newMilestone, type MilestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import MilestoneFields from './MilestoneFields.svelte';
	import MilestoneRow from './MilestoneRow.svelte';
	import Dialog from './ui/Dialog.svelte';
	import EmptyState from './ui/EmptyState.svelte';

	let { goal, today, color }: { goal: GoalDetail; today: string; color?: AreaColor } = $props();

	/** The current one and a few after it. The rest would push everything else off a phone. */
	const SHOWN = 5;

	const id = $props.id();
	const empty = (): MilestoneForm => ({ title: '', dueDate: '', celebrate: false });
	const addAction = new Action();
	const orderAction = new Action();
	let form = $state(empty());
	let adding = $state(false);
	let saved = $state(false);
	let showDone = $state(false);
	let showAll = $state(false);
	let archived = $state(false);
	let ordering = $state(false);
	let announcement = $state('');
	let fields = $state<HTMLElement>();
	guardUnsaved(() => form.title.trim() !== '');

	// Holds the answer to a change until the goal is loaded again, which may fail.
	let milestones = $derived(goal.milestones);
	const editable = $derived(goal.archivedAt === null);
	const isKept = watchRows();
	const active = $derived(milestones.filter(({ archivedAt }) => archivedAt === null));
	// One that another device archived stays here for as long as its row holds changes.
	const current = $derived(
		milestones.filter(({ id, archivedAt }) => archivedAt === null || isKept(id))
	);
	const old = $derived(milestones.filter((one) => !current.includes(one)));
	const done = $derived(current.filter(({ completedAt }) => completedAt !== null));
	const open = $derived(current.filter(({ completedAt }) => completedAt === null));
	const more = $derived(open.length - SHOWN);

	function send(milestoneId: string) {
		return async (changes: PatchMilestoneInput) => {
			const answer = await patchMilestone(milestoneId, changes);
			milestones = milestones.map((one) => (one.id === milestoneId ? answer : one));
			return answer;
		};
	}

	/** A restored milestone comes last, so undoing also needs the order as it is now. */
	function rememberPlace() {
		const goalId = goal.id;
		const order = active.map((one) => one.id);
		// The list may have changed meanwhile. The milestone is back then, only at the end.
		return () => reorderMilestones(goalId, order).catch(() => undefined);
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await addAction.run(async () => {
			const added = await createMilestone(goal.id, newMilestone(form));
			milestones = [...milestones, added];
		});
		if (!saved) return;
		form = empty();
		// A goal is mostly cut into several steps at once.
		fields?.querySelector('input')?.focus();
	}

	async function move({ id: milestoneId, title }: Milestone, places: number) {
		const ids = active.map((milestone) => milestone.id);
		const among = active.filter((one) => one.completedAt === null).map((one) => one.id);
		const order = movedWithin(ids, among, milestoneId, places);
		if (order.join() === ids.join()) return;
		announcement = '';
		const succeeded = await orderAction.run(async () => {
			await reorderMilestones(goal.id, order);
			milestones = [
				...active.toSorted((one, other) => order.indexOf(one.id) - order.indexOf(other.id)),
				...milestones.filter((one) => !active.includes(one))
			];
		});
		if (succeeded) {
			const position = order.filter((one) => among.includes(one)).indexOf(milestoneId) + 1;
			announcement = m.milestone_moved({ title, position, total: among.length });
		}
	}
</script>

{#snippet moveButton(milestone: Milestone, places: number, label: string, atEnd: boolean)}
	<button
		type="button"
		class="icon-button"
		aria-disabled={orderAction.pending || atEnd}
		aria-label={label}
		onclick={() => void move(milestone, places)}
	>
		{#if places < 0}
			<ArrowUpIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{:else}
			<ArrowDownIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{/if}
	</button>
{/snippet}

{#snippet addButton()}
	<button type="button" class="button" onclick={() => (adding = true)}>
		<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{m.milestone_add()}
	</button>
{/snippet}

<section class="card" aria-labelledby={id}>
	<h2 {id} class="text-heading">{m.milestones_heading()}</h2>
	<p role="status" class="sr-only">{announcement}</p>
	<ErrorNote error={orderAction.error} />
	{#if current.length === 0}
		<EmptyState text={m.milestones_empty()}>
			{#if editable}{@render addButton()}{/if}
		</EmptyState>
	{:else}
		{#if done.length > 0}
			<button
				type="button"
				class="flex min-h-11 items-center gap-2 font-semibold"
				aria-expanded={showDone}
				onclick={() => (showDone = !showDone)}
			>
				{m.milestone_done_count({ count: done.length })}
				<CaretDownIcon
					weight="bold"
					size="0.9375rem"
					class={showDone ? 'rotate-180' : ''}
					aria-hidden="true"
				/>
			</button>
		{/if}
		<!-- One list, so that a row keeps what was typed in it when it goes from open to done. -->
		<ul>
			{#each [...done, ...open] as milestone, place (milestone.id)}
				{const index = $derived(place - done.length)}
				<MilestoneRow
					{milestone}
					{editable}
					{today}
					{color}
					now={index === 0}
					label={index === 1 ? m.milestone_after() : undefined}
					hidden={index < 0 ? !showDone : index >= SHOWN && !showAll}
					send={send(milestone.id)}
					{rememberPlace}
				>
					{#snippet order()}
						{#if ordering && index >= 0 && open.length > 1}
							{const { title } = $derived(milestone)}
							{@render moveButton(milestone, -1, m.milestone_up({ title }), index === 0)}
							{@render moveButton(
								milestone,
								1,
								m.milestone_down({ title }),
								index === open.length - 1
							)}
						{/if}
					{/snippet}
				</MilestoneRow>
			{/each}
		</ul>
		<div class="mt-4 flex flex-wrap gap-2">
			{#if more > 0 && !showAll}
				<button type="button" class="button" onclick={() => (showAll = true)}>
					{m.milestone_show_more({ count: more })}
				</button>
			{/if}
			{#if editable}
				{@render addButton()}
				{#if open.length > 1}
					<button type="button" class="button-quiet" onclick={() => (ordering = !ordering)}>
						{ordering ? m.milestone_order_done() : m.milestone_order()}
					</button>
				{/if}
			{/if}
		</div>
	{/if}
	{#if old.length > 0 || archived}
		<label class="choice mt-2">
			<input type="checkbox" bind:checked={archived} />
			{m.show_archive()}
		</label>
	{/if}
	{#if archived}
		<ul>
			{#each old as milestone (milestone.id)}
				<MilestoneRow {milestone} {editable} {today} send={send(milestone.id)} />
			{:else}
				<li class="py-3 text-ink-soft">{m.archive_empty()}</li>
			{/each}
		</ul>
	{/if}
</section>

<Dialog bind:open={adding} title={m.milestone_new()}>
	<form onsubmit={add}>
		<fieldset bind:this={fields} disabled={addAction.pending} class="min-w-0" data-autofocus>
			<MilestoneFields bind:form />
		</fieldset>
		<button class="button-solid mt-5 w-full" aria-disabled={addAction.pending}>
			{addAction.pending ? m.saving() : m.milestone_add()}
		</button>
		<p role="status" class="mt-2">{saved && form.title === '' ? m.saved() : ''}</p>
		<ErrorNote error={addAction.error} />
	</form>
</Dialog>
