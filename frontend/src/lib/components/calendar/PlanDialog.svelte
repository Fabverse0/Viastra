<script lang="ts">
	import { untrack } from 'svelte';
	import { resolve } from '$app/paths';
	import { getTask, patchTask, planOccurrence, type TaskPlan } from '#lib/api/tasks.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { whenText } from '#lib/calendar/describe.js';
	import { minutesInto } from '#lib/calendar/hours.js';
	import { planForm, planOf, withPlanStart, type PlanForm } from '#lib/calendar/plan-form.js';
	import { showUndo } from '#lib/calendar/undo.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { Action, useResource } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatNearDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import CalendarError from './CalendarError.svelte';
	import PlanFields from './PlanFields.svelte';
	import type { PlanTarget } from './types.js';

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
	const initialForm = untrack(() => planForm(target));
	let edited = $state<PlanForm>();

	// Only for what the form says about the task. Planning works without it.
	const task = useResource((signal) => getTask(id, { signal }));
	const plan = $derived(isOccurrence ? null : (task.data?.plan ?? null));
	/** Whether the occurrence is not where the rule has it, or has hours of its own. */
	const isChanged = item !== undefined && isOccurrence && (item.moved || item.startTime !== null);

	// A due task can already have a plan on another day. Use it until the user edits the form.
	const proposed = $derived.by(() => {
		if (entry?.kind !== 'deadline' || !plan || plan.date < board.today) return initialForm;
		const { date, startTime, endTime } = plan;
		return { date, hasHours: true, startTime, endTime };
	});
	const form = $derived(edited ?? proposed);
	// Back to another page takes this dialog with it, so it asks first.
	guardUnsaved(
		() => open && edited !== undefined && JSON.stringify(edited) !== JSON.stringify(proposed)
	);

	function editPlan(fields: Partial<PlanForm>) {
		edited = { ...form, ...fields };
	}

	const done = $derived(entry ? board.ticks.isDone(entry) : false);

	type Change = { save: () => Promise<unknown>; undo: () => Promise<unknown>; text: string };

	async function send({ save, undo, text }: Change, day: string) {
		await action.run(save, () => {
			open = false;
			onsaved(day);
			showUndo(text, undo);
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
		edited = form;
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
				<input
					type="checkbox"
					checked={form.hasHours}
					onchange={(event) => editPlan({ hasHours: event.currentTarget.checked })}
				/>
				{m.calendar_plan_hours()}
			</label>
		{/if}
		<PlanFields
			date={form.date}
			startTime={form.startTime}
			endTime={form.endTime}
			hasHours={form.hasHours}
			ondate={(date: string) => editPlan({ date })}
			onstart={(time: string) => editPlan(withPlanStart(form, time))}
			onend={(time: string) => editPlan({ endTime: time })}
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
