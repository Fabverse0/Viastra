<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { Milestone, PatchMilestoneInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { closeDetails } from '#lib/goals/details.js';
	import { milestoneChanges, milestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import MilestoneFields from './MilestoneFields.svelte';
	import MilestoneTasks from './MilestoneTasks.svelte';

	let {
		milestone,
		editable,
		send,
		order
	}: {
		milestone: Milestone;
		/** False for a goal in the archive. */
		editable: boolean;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchMilestoneInput) => Promise<Milestone>;
		/** Buttons that change its place in the list. */
		order?: Snippet;
	} = $props();

	const action = new Action();
	const draft = useDraft(() => milestone, milestoneForm, milestoneChanges);
	let editor = $state<HTMLDetailsElement>();
	let tasksOpened = $state(false);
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
		await action.run(() => send({ completed }));
		// The browser has already changed the box, also when saving failed.
		box.checked = done;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (draft.changed && (await draft.save(action, send))) closeDetails(editor);
	}

	function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		void action.run(() => send({ archived: true }));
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
					disabled={!editable}
					aria-disabled={action.pending}
					onclick={(event) => {
						if (action.pending) event.preventDefault();
					}}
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
		{#if milestone.archivedAt === null}
			<div class="ml-auto flex gap-2">{@render order?.()}</div>
		{:else if editable}
			<button
				type="button"
				class="button aria-disabled:opacity-60"
				aria-disabled={action.pending}
				onclick={() => void action.run(() => send({ archived: false }))}
			>
				{m.restore()}<span class="sr-only">: {milestone.title}</span>
			</button>
		{/if}
	</div>
	<ErrorNote error={action.error} />
	{#if milestone.archivedAt === null}
		<div class="pl-3">
			<details
				ontoggle={(event) => {
					if (event.currentTarget.open) tasksOpened = true;
				}}
			>
				<summary class="min-h-11 py-2">
					{m.milestone_tasks()}<span class="sr-only">: {milestone.title}</span>
				</summary>
				<!-- Loaded once opened, so that a long goal does not send a request per milestone. It
				stays after that, because it may hold a task that is still being typed. -->
				{#if tasksOpened}<MilestoneTasks milestoneId={milestone.id} {editable} />{/if}
			</details>
			{#if editable}
				<details bind:this={editor}>
					<summary class="min-h-11 py-2">
						{m.edit()}<span class="sr-only">: {milestone.title}</span>
					</summary>
					<form onsubmit={save} class="pb-4">
						<fieldset disabled={action.pending} class="min-w-0">
							<MilestoneFields bind:form={draft.form} />
						</fieldset>
						<div class="mt-4 flex flex-wrap gap-2">
							<button
								class="button aria-disabled:opacity-60"
								aria-disabled={action.pending || !draft.changed}
							>
								{m.save()}
							</button>
							<button
								type="button"
								class="button aria-disabled:opacity-60"
								aria-disabled={action.pending}
								onclick={archive}
							>
								{m.archive()}
							</button>
						</div>
					</form>
				</details>
			{/if}
		</div>
	{/if}
</li>
