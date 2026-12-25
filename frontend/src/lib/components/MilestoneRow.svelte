<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import CaretDownIcon from 'phosphor-svelte/lib/CaretDownIcon';
	import type { AreaColor } from '#lib/api/areas.js';
	import { patchMilestone, type Milestone, type PatchMilestoneInput } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { keepWhile } from '#lib/data/kept.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { daysBetween, formatShortDay } from '#lib/dates.js';
	import { milestoneChanges, milestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import ErrorNote from './ErrorNote.svelte';
	import MilestoneFields from './MilestoneFields.svelte';
	import MilestoneTasks from './MilestoneTasks.svelte';
	import Dialog from './ui/Dialog.svelte';
	import Tick from './ui/Tick.svelte';

	let {
		milestone,
		editable,
		today,
		now = false,
		label,
		color,
		hidden = false,
		send,
		rememberPlace,
		order
	}: {
		milestone: Milestone;
		/** False for a goal in the archive. */
		editable: boolean;
		today: string;
		/** Whether this is the one that is being worked on. */
		now?: boolean;
		/** Stands above the row, for the first one of a group. */
		label?: string;
		color?: AreaColor;
		/** Out of sight, while it keeps what was typed. */
		hidden?: boolean;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchMilestoneInput) => Promise<Milestone>;
		/** Returns a function that puts the milestone back where it is now. */
		rememberPlace?: () => () => Promise<void>;
		/** Buttons that change its place in the list. */
		order?: Snippet;
	} = $props();

	const id = $props.id();
	const action = new Action();
	const draft = useDraft(() => milestone, milestoneForm, milestoneChanges);
	let editing = $state(false);
	// Opens by itself when it becomes the current one.
	let expanded = $derived(now);
	let opened = $state(false);
	let discarded = $state(false);
	guardUnsaved(() => draft.changed);
	keepWhile(
		untrack(() => milestone.id),
		() => draft.changed && !discarded
	);
	$effect(() => {
		if (expanded && !hidden) opened = true;
	});

	const done = $derived(milestone.completedAt !== null);
	const days = $derived(milestone.dueDate === null ? 0 : daysBetween(today, milestone.dueDate));
	const due = $derived.by(() => {
		if (milestone.dueDate === null) return undefined;
		const date = formatShortDay(milestone.dueDate);
		if (done || days > 31) return m.task_due_on({ date });
		if (days < 0) return m.milestone_overdue({ date });
		if (days === 0) return m.milestone_due_today();
		return days === 1
			? m.milestone_due_tomorrow({ date })
			: m.milestone_due_in({ date, count: days });
	});

	async function complete(completed: boolean) {
		const { id: milestoneId, title } = milestone;
		if (!(await action.run(() => send({ completed }))) || !completed) return;
		toast.show({
			text: m.milestone_completed({ title }),
			undo: async () => {
				await patchMilestone(milestoneId, { completed: false });
				await refreshAll();
			}
		});
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (draft.changed && (await draft.save(action, send))) editing = false;
	}

	async function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		const { id: milestoneId, title } = milestone;
		const putBack = rememberPlace?.();
		discarded = true;
		if (!(await action.run(() => send({ archived: true })))) {
			discarded = false;
			return;
		}
		editing = false;
		toast.show({
			text: m.goal_put_away({ title }),
			undo: async () => {
				await patchMilestone(milestoneId, { archived: false });
				await putBack?.();
				await refreshAll();
			}
		});
	}
</script>

<li {hidden}>
	{#if label}
		<p class="pt-5 pb-1 text-caption font-semibold text-ink-soft">{label}</p>
	{/if}
	<div class="flex items-start gap-2 py-1">
		<div class="min-w-0 flex-1">
			{#if now}
				<p class="pt-1 text-caption font-semibold text-signal">{m.milestone_now()}</p>
			{/if}
			{#if milestone.archivedAt === null}
				<h3 class={now ? 'text-heading' : 'text-task'}>
					<button
						type="button"
						class="flex min-h-11 w-full items-center gap-2 text-start"
						aria-expanded={expanded}
						aria-controls="{id}-more"
						onclick={() => (expanded = !expanded)}
					>
						<span class={['min-w-0 wrap-anywhere', done && 'text-ink-soft line-through']}>
							{milestone.title}
						</span>
						<CaretDownIcon
							weight="bold"
							size="0.9375rem"
							class={['shrink-0 text-ink-soft', expanded && 'rotate-180']}
							aria-hidden="true"
						/>
					</button>
				</h3>
			{:else}
				<h3 class="flex min-h-11 items-center text-task wrap-anywhere">{milestone.title}</h3>
			{/if}
			{#if due || (milestone.celebrate && !done)}
				<p class="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-caption text-ink-soft">
					{#if due}
						<span class={!done && days < 0 ? 'chip-late' : ''}>{due}</span>
					{/if}
					{#if milestone.celebrate && !done}<span>{m.milestone_celebrated()}</span>{/if}
				</p>
			{/if}
		</div>
		{#if milestone.archivedAt === null}
			<Tick
				checked={done}
				label={milestone.title}
				{color}
				disabled={!editable}
				onchange={complete}
			/>
		{:else if editable}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => void action.run(() => send({ archived: false }))}
			>
				{m.restore()}<span class="sr-only">: {milestone.title}</span>
			</button>
		{/if}
	</div>
	<div class="flex gap-2 not-empty:pb-2">{@render order?.()}</div>
	{#if !editing}<ErrorNote error={action.error} />{/if}
	{#if milestone.archivedAt === null}
		<div id="{id}-more" hidden={!expanded} class="pb-4">
			<!-- Loaded once opened, so that a long goal does not send a request per milestone. It stays
			after that, because it may hold a task that is still being typed. -->
			{#if opened}<MilestoneTasks milestoneId={milestone.id} {editable} />{/if}
			{#if editable}
				<button type="button" class="button-quiet mt-1 -ml-3" onclick={() => (editing = true)}>
					{m.edit()}<span class="sr-only">: {milestone.title}</span>
				</button>
			{/if}
		</div>
	{/if}
	<Dialog bind:open={editing} title={m.milestone_edit()}>
		<form onsubmit={save}>
			<fieldset disabled={action.pending} class="min-w-0">
				<MilestoneFields bind:form={draft.form} />
			</fieldset>
			<div class="mt-5 flex flex-wrap gap-2">
				<button class="button-solid flex-1" aria-disabled={action.pending || !draft.changed}>
					{m.save()}
				</button>
				<button type="button" class="button" aria-disabled={action.pending} onclick={archive}>
					{m.archive()}
				</button>
			</div>
		</form>
		<ErrorNote error={action.error} />
	</Dialog>
</li>
