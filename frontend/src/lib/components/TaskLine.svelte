<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import type { AreaColor } from '#lib/api/areas.js';
	import { setOccurrenceStatus, type OccurrenceStatus } from '#lib/api/tasks.js';
	import { rememberFocus } from '#lib/data/focus.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { daysBetween, formatShortDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { completion } from '#lib/tasks/completion.js';
	import { dayItemKey, type DayItem } from '#lib/tasks/day.js';
	import { describeRule } from '#lib/tasks/describe.js';
	import { HOLD_MS, settling } from '#lib/tasks/settling.svelte.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import ErrorNote from './ErrorNote.svelte';
	import Tick from './ui/Tick.svelte';

	let {
		item,
		color,
		today,
		details = [],
		showDue = true,
		lead = false,
		skippable = false,
		completable = true,
		ondone,
		actions
	}: {
		item: DayItem;
		/** The colour of its area. */
		color?: AreaColor;
		/** Marks a task as late when it was due before this day. */
		today?: string;
		/** More about the task, in words. */
		details?: string[];
		/** False when the list already says for which day it is. */
		showDue?: boolean;
		/** The one large task of the focus card. */
		lead?: boolean;
		/** Offers to skip an occurrence of a recurring task. */
		skippable?: boolean;
		completable?: boolean;
		/** Called when the tick was saved. Says whether it was done without the keyboard. */
		ondone?: (animated: boolean) => void;
		actions?: Snippet;
	} = $props();

	const action = new Action();
	/** The state that was just chosen, until the data on screen agrees. */
	let choice = $state.raw<{ task: DayItem['task']; completed: boolean }>();
	const chosen = $derived(
		choice && (choice.task === item.task || settling.has(dayItemKey(item)))
			? choice.completed
			: undefined
	);
	let animated = $state(false);

	const task = $derived(item.task);
	const done = $derived(chosen ?? item.status === 'done');
	const recurs = $derived(task.recurrenceRule !== null);
	// A recurring task has no completion of its own, only its occurrences do.
	const canComplete = $derived(
		completable && task.archivedAt === null && (!recurs || item.occurrenceDate !== null)
	);
	const daysLate = $derived(
		today && task.dueDate && !done ? Math.max(0, daysBetween(task.dueDate, today)) : 0
	);
	const words = $derived(
		[
			item.status === 'skipped' && m.occurrence_skipped(),
			showDue &&
				daysLate === 0 &&
				task.dueDate &&
				m.task_due_on({ date: formatShortDay(task.dueDate) }),
			task.recurrenceRule !== null && describeRule(task.recurrenceRule, task.recurrenceStart ?? ''),
			...details
		].filter((word) => typeof word === 'string')
	);

	/** Counts the ticks, because the page can still be loading the last one when the next comes. */
	let turn = 0;

	async function toggle(completed: boolean) {
		if (action.pending) return;
		const mine = ++turn;
		const { save, undo } = completion(item);
		const key = dayItemKey(item);
		const { title } = task;
		const started = performance.now();
		// What someone does with the keyboard, or without wanting motion, is there at once.
		animated =
			!document.activeElement?.matches(':focus-visible') &&
			!matchMedia('(prefers-reduced-motion: reduce)').matches;
		const previous = choice;
		choice = { task, completed };
		if (completed && animated) settling.hold(item);
		else settling.drop(key);
		const saved = await action.run(
			() => save(completed),
			() => {
				if (!completed) return;
				ondone?.(animated);
				toast.show({
					text: m.task_done({ title }),
					undo: async () => {
						turn++;
						settling.drop(key);
						choice = undefined;
						await undo();
						await refreshAll();
					}
				});
			}
		);
		if (mine !== turn) return;
		if (saved && settling.has(key)) {
			await new Promise((wait) => setTimeout(wait, HOLD_MS - (performance.now() - started)));
			if (mine !== turn) return;
			const restoreFocus = rememberFocus();
			settling.letGo(key);
			await restoreFocus();
			return;
		}
		settling.drop(key);
		if (!saved) choice = previous;
	}

	function setStatus(status: OccurrenceStatus) {
		const date = item.occurrenceDate;
		if (date) void action.run(() => setOccurrenceStatus(task.id, date, status));
	}
</script>

<div class="flex min-h-13 items-center gap-2">
	<div class={['min-w-0 flex-1', lead ? 'py-1' : 'py-2']}>
		<a
			href={resolve('/(app)/tasks/[id]', { id: task.id })}
			class={[
				'title wrap-anywhere',
				lead
					? 'block text-focus text-balance'
					: 'inline-block min-w-11 align-top text-task leading-6',
				(done || item.status === 'skipped') && 'text-muted-foreground'
			]}
		>
			<span class={['strike', done && 'done', animated && 'animated']}>{task.title}</span>
		</a>
		{#if daysLate > 0 || words.length > 0 || (skippable && item.occurrenceDate)}
			<p class="mt-0.5 flex flex-wrap gap-x-2 text-caption text-muted-foreground">
				{#if daysLate > 0}
					<span class="late">
						{daysLate === 1 ? m.task_late_day() : m.task_late_days({ count: daysLate })}
					</span>
				{/if}
				{#each words as word, index (index)}<span class="wrap-anywhere">{word}</span>{/each}
				{#if skippable && item.occurrenceDate && item.status === 'open' && !done}
					<button
						type="button"
						class="inline"
						aria-disabled={action.pending}
						aria-label={m.occurrence_skip_label({ title: task.title })}
						onclick={() => setStatus('skipped')}
					>
						{m.occurrence_skip()}
					</button>
				{:else if skippable && item.status === 'skipped'}
					<button
						type="button"
						class="inline"
						aria-disabled={action.pending}
						aria-label={m.occurrence_undo_skip_label({ title: task.title })}
						onclick={() => setStatus('open')}
					>
						{m.occurrence_undo_skip()}
					</button>
				{/if}
			</p>
		{/if}
	</div>
	{@render actions?.()}
	{#if canComplete}
		<Tick checked={done} label={task.title} {color} onchange={toggle} />
	{/if}
</div>
<ErrorNote error={action.error} />

<style>
	.title {
		position: relative;
		text-underline-offset: 4px;
	}
	/*
	 * The title and the button below it are small to look at, but 44px to touch. Each reaches away
	 * from the other, so that a tap on a title never skips the task.
	 */
	.title::after,
	.inline::after {
		content: '';
		position: absolute;
	}
	.title::after {
		inset: -0.875rem 0 -0.5rem;
	}
	.inline::after {
		inset: -0.125rem -0.5rem -1.375rem;
	}
	/* The line through each row of a title. A line of its own could not follow the text. */
	.strike {
		background: linear-gradient(currentColor, currentColor) 0 56% / 0 1.5px no-repeat;
	}
	.done {
		background-size: 100% 1.5px;
	}
	.done.animated {
		transition: background-size 220ms var(--ease-enter) 80ms;
	}
	.late {
		color: var(--color-late);
		font-weight: 700;
	}
	:global(.card-ink) .late {
		color: var(--color-late-soft);
	}
	.inline {
		position: relative;
		color: var(--foreground);
		font-weight: 650;
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	@media (hover: hover) and (pointer: fine) {
		.title:hover {
			text-decoration: underline;
		}
	}
</style>
