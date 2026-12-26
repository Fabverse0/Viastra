<script lang="ts" module>
	import type { TaskEntry, DeadlineEntry } from '#lib/calendar/entries.js';

	/** A task to give hours, or one occurrence of a recurring task. */
	export type PlanTarget = {
		id: string;
		title: string;
		occurrenceDate: string | null;
		/** Where the form opens. The minutes are after 03:00 of the date. */
		date: string;
		start: number;
		end: number;
		hasHours: boolean;
		/** When it is in the calendar already, so that it can be ticked. */
		entry?: TaskEntry | DeadlineEntry;
	};
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import { resolve } from '$app/paths';
	import { getTask, patchTask, planOccurrence, type TaskPlan } from '#lib/api/tasks.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { whenText } from '#lib/calendar/describe.js';
	import { minutesInto } from '#lib/calendar/hours.js';
	import { planForm, planOf, withPlanStart } from '#lib/calendar/plan-form.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { Action, refreshAll, useResource } from '#lib/data/resource.svelte.js';
	import { formatNearDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import CalendarError from './CalendarError.svelte';
	import PlanFields from './PlanFields.svelte';

	let {
		target,
		onclose,
		onsaved
	}: {
		/** Put the dialog in a {#key} when this changes. */
		target: PlanTarget;
		onclose: () => void;
		onsaved: (date: string) => void;
	} = $props();

	const board = getBoard();
	const action = new Action();
	const { id, title, occurrenceDate, entry } = untrack(() => target);
	const isOccurrence = occurrenceDate !== null;
	const item = entry?.kind === 'task' ? entry.item : undefined;
	let open = $state(true);
	let form = $state(untrack(() => planForm(target)));

	// Only for what the form says about the task. Planning works without it.
	const task = useResource((signal) => getTask(id, { signal }));
	const plan = $derived(isOccurrence ? null : (task.data?.plan ?? null));
	/** Whether the occurrence is not where the rule has it, or has hours of its own. */
	const isChanged = item !== undefined && isOccurrence && (item.moved || item.startTime !== null);

	// A due task can have a plan on another day, which is what gets changed then.
	let isProposed = entry?.kind === 'deadline';
	$effect(() => {
		if (!isProposed || !plan) return;
		isProposed = false;
		const { date, startTime, endTime } = plan;
		if (date >= board.today) form = { date, hasHours: true, startTime, endTime };
	});

	const done = $derived(entry ? board.ticks.isDone(entry) : false);

	type Change = { save: () => Promise<unknown>; undo: () => Promise<unknown>; text: string };

	async function send({ save, undo, text }: Change, day: string) {
		await action.run(save, () => {
			open = false;
			onsaved(day);
			toast.show({
				text,
				undo: async () => {
					await undo();
					await refreshAll();
				}
			});
		});
	}

	/** What a one-off task had, also when another device changed it a moment ago. */
	let before: TaskPlan | null = null;
	async function patchPlan(next: TaskPlan | null) {
		before = (await getTask(id)).plan ?? null;
		await patchTask(id, { plan: next });
	}
	const putBack = () => patchTask(id, { plan: before });

	const occurrencePlan = item && {
		date: item.date,
		startTime: item.startTime,
		endTime: item.endTime
	};
	const putOccurrenceBack = () =>
		planOccurrence(id, occurrenceDate ?? '', isChanged ? (occurrencePlan ?? null) : null);

	function save(event: SubmitEvent) {
		event.preventDefault();
		const { date, hasHours, startTime, endTime } = form;
		if (hasHours && startTime === endTime) return;
		isProposed = false;
		const when = whenText({ date, start: hasHours ? minutesInto(startTime) : null }, board.today);
		if (occurrenceDate !== null) {
			const text = m.calendar_others_stay({ text: m.calendar_moved({ title, when }) });
			const sent = planOf($state.snapshot(form));
			void send(
				{ save: () => planOccurrence(id, occurrenceDate, sent), undo: putOccurrenceBack, text },
				date
			);
			return;
		}
		void send(
			{
				save: () => patchPlan({ date, startTime, endTime }),
				undo: putBack,
				text: m.calendar_scheduled({ title, when })
			},
			date
		);
	}

	const clear = () =>
		send(
			{ save: () => patchPlan(null), undo: putBack, text: m.calendar_unplanned({ title }) },
			target.date
		);

	const reset = () =>
		send(
			{
				save: () => planOccurrence(id, occurrenceDate ?? '', null),
				undo: putOccurrenceBack,
				text: m.calendar_put_back({ title })
			},
			occurrenceDate ?? target.date
		);

	async function tick() {
		if (!entry) return;
		open = false;
		await board.ticks.set(entry, !done);
	}
</script>

<Dialog
	bind:open
	title={entry?.hours || isOccurrence ? m.calendar_plan_edit() : m.calendar_plan_new()}
	{onclose}
>
	<p class="mb-1 text-heading wrap-anywhere">{title}</p>
	<p class="mb-4 text-caption text-ink-soft">
		{#if isOccurrence}
			{m.calendar_plan_single()}
		{:else if task.data}
			{task.data.dueDate
				? m.calendar_plan_due({ date: formatNearDay(task.data.dueDate, board.today) })
				: m.calendar_plan_no_due()}
		{:else}
			&nbsp;
		{/if}
	</p>
	<ErrorNote error={task.error} onretry={task.reload} />
	<form onsubmit={save}>
		{#if isOccurrence}
			<label class="choice mb-2">
				<input type="checkbox" bind:checked={form.hasHours} />
				{m.calendar_plan_hours()}
			</label>
		{/if}
		<PlanFields
			date={form.date}
			startTime={form.startTime}
			endTime={form.endTime}
			hasHours={form.hasHours}
			ondate={(date) => (form.date = date)}
			onstart={(time) => Object.assign(form, withPlanStart(form, time))}
			onend={(time) => (form.endTime = time)}
		/>
		<CalendarError error={action.error} />
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.calendar_plan_save()}
		</button>
	</form>
	<div class="mt-5 flex flex-wrap gap-2 border-t border-hairline pt-5">
		{#if entry && board.ticks.canTick(entry, board.today)}
			<button type="button" class="button" onclick={tick}>
				{done ? m.calendar_mark_open() : m.calendar_mark_done()}
			</button>
		{/if}
		{#if plan}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => void clear()}
			>
				{m.calendar_plan_clear()}
			</button>
		{/if}
		{#if isChanged}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => void reset()}
			>
				{m.calendar_plan_reset()}
			</button>
		{/if}
		<a class="button" href={resolve('/(app)/tasks/[id]', { id })}>{m.calendar_open_task()}</a>
	</div>
</Dialog>
