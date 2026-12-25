<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import { patchTask, setOccurrenceStatus, type OccurrenceStatus } from '#lib/api/tasks.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { formatShortDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { DayItem } from '#lib/tasks/day.js';
	import { describeRule } from '#lib/tasks/describe.js';
	import ErrorNote from './ErrorNote.svelte';

	let {
		item,
		areaName,
		skippable = false,
		actions
	}: {
		item: DayItem;
		areaName?: string;
		/** Offers to skip an occurrence of a recurring task. */
		skippable?: boolean;
		actions?: Snippet;
	} = $props();

	const action = new Action();
	const task = $derived(item.task);
	const done = $derived(item.status === 'done');
	const recurs = $derived(task.recurrenceRule !== null);
	// A recurring task has no completion of its own, only its occurrences do.
	const canComplete = $derived(
		task.archivedAt === null && (!recurs || item.occurrenceDate !== null)
	);
	const details = $derived(
		[
			item.status === 'skipped' && m.occurrence_skipped(),
			task.dueDate && m.task_due_on({ date: formatShortDay(task.dueDate) }),
			task.recurrenceRule !== null && describeRule(task.recurrenceRule, task.recurrenceStart ?? ''),
			areaName
		].filter((detail) => typeof detail === 'string')
	);

	async function toggle(event: Event & { currentTarget: HTMLInputElement }) {
		const box = event.currentTarget;
		const completed = box.checked;
		await action.run(() =>
			item.occurrenceDate
				? setOccurrenceStatus(task.id, item.occurrenceDate, completed ? 'done' : 'open')
				: patchTask(task.id, { completed })
		);
		// The browser has already changed the box, also when saving failed.
		box.checked = done;
	}

	function setStatus(status: OccurrenceStatus) {
		const date = item.occurrenceDate;
		if (date) void action.run(() => setOccurrenceStatus(task.id, date, status));
	}
</script>

<li class="border-b py-1">
	<div class="flex flex-wrap items-center gap-x-2">
		{#if canComplete}
			<label class="grid size-11 shrink-0 cursor-pointer place-items-center">
				<input
					type="checkbox"
					class="size-5"
					checked={done}
					aria-disabled={action.pending}
					onclick={(event) => {
						if (action.pending) event.preventDefault();
					}}
					onchange={toggle}
				/>
				<span class="sr-only">{task.title}</span>
			</label>
		{/if}
		<div class="min-w-40 flex-1 py-2">
			<a
				href={resolve('/(app)/tasks/[id]', { id: task.id })}
				class={['wrap-anywhere underline-offset-4 hover:underline', done && 'line-through']}
			>
				{task.title}
			</a>
			{#if details.length > 0}
				<p class="text-sm text-muted-foreground">{details.join(' · ')}</p>
			{/if}
		</div>
		<div class="ml-auto flex flex-wrap justify-end gap-2">
			{#if skippable && item.occurrenceDate && item.status === 'open'}
				<button
					type="button"
					class="button"
					aria-disabled={action.pending}
					aria-label={m.occurrence_skip_label({ title: task.title })}
					onclick={() => setStatus('skipped')}
				>
					{m.occurrence_skip()}
				</button>
			{:else if skippable && item.status === 'skipped'}
				<button
					type="button"
					class="button"
					aria-disabled={action.pending}
					aria-label={m.occurrence_undo_skip_label({ title: task.title })}
					onclick={() => setStatus('open')}
				>
					{m.occurrence_undo_skip()}
				</button>
			{/if}
			{@render actions?.()}
		</div>
	</div>
	<ErrorNote error={action.error} />
</li>
