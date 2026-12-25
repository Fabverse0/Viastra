<script lang="ts">
	import type { Snippet } from 'svelte';
	import { patchMilestone, type Milestone } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { milestoneChanges, milestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import MilestoneFields from './MilestoneFields.svelte';
	import MilestoneTasks from './MilestoneTasks.svelte';

	let {
		milestone,
		editable,
		order
	}: {
		milestone: Milestone;
		/** False for a goal in the archive. */
		editable: boolean;
		/** Buttons that change its place in the list. */
		order?: Snippet;
	} = $props();

	const action = new Action();
	const draft = useDraft(() => milestone, milestoneForm, milestoneChanges);
	let editing = $state(false);
	let tasksOpen = $state(false);
	guardUnsaved(() => draft.changed);

	const done = $derived(milestone.completedAt !== null);
	const details = $derived(
		[
			milestone.dueDate && m.task_due_on({ date: formatShortDay(milestone.dueDate) }),
			milestone.celebrate && !done && m.milestone_celebrated()
		].filter((detail) => typeof detail === 'string')
	);

	async function toggle(event: Event & { currentTarget: HTMLInputElement }) {
		const box = event.currentTarget;
		const completed = box.checked;
		await action.run(() => patchMilestone(milestone.id, { completed }));
		// The browser has already changed the box, also when saving failed.
		box.checked = done;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (await draft.save(action, (changes) => patchMilestone(milestone.id, changes))) {
			editing = false;
		}
	}

	function setArchived(archived: boolean) {
		void action.run(() => patchMilestone(milestone.id, { archived }));
	}
</script>

<li class="border-b py-2">
	<div class="flex flex-wrap items-center gap-x-2">
		{#if milestone.archivedAt === null}
			<label class="grid size-11 shrink-0 cursor-pointer place-items-center">
				<input
					type="checkbox"
					class="size-5"
					checked={done}
					disabled={action.pending || !editable}
					onchange={toggle}
				/>
				<span class="sr-only">{milestone.title}</span>
			</label>
		{/if}
		<div class="min-w-40 flex-1 py-2">
			<h3 class={['font-semibold wrap-anywhere', done && 'line-through']}>{milestone.title}</h3>
			{#if details.length > 0}
				<p class="text-sm text-muted-foreground">{details.join(' · ')}</p>
			{/if}
		</div>
		{#if milestone.archivedAt !== null}
			<button
				type="button"
				class="button"
				disabled={action.pending || !editable}
				onclick={() => setArchived(false)}
			>
				{m.restore()}<span class="sr-only">: {milestone.title}</span>
			</button>
		{:else}
			<div class="ml-auto flex gap-2">{@render order?.()}</div>
		{/if}
	</div>
	<ErrorNote error={action.error} />
	{#if milestone.archivedAt === null}
		<div class="pl-3">
			<details bind:open={tasksOpen}>
				<summary class="min-h-11 py-2">
					{m.milestone_tasks()}<span class="sr-only">: {milestone.title}</span>
				</summary>
				<!-- Loaded only once opened, so that a long goal does not send a request per milestone. -->
				{#if tasksOpen}<MilestoneTasks milestoneId={milestone.id} />{/if}
			</details>
			{#if editable}
				<details bind:open={editing}>
					<summary class="min-h-11 py-2">
						{m.edit()}<span class="sr-only">: {milestone.title}</span>
					</summary>
					<form onsubmit={save} class="pb-4">
						<fieldset disabled={action.pending} class="min-w-0">
							<MilestoneFields bind:form={draft.form} />
							<div class="mt-4 flex flex-wrap gap-2">
								<button class="button" disabled={!draft.changed}>{m.save()}</button>
								<button type="button" class="button" onclick={() => setArchived(true)}>
									{m.archive()}
								</button>
							</div>
						</fieldset>
					</form>
				</details>
			{/if}
		</div>
	{/if}
</li>
