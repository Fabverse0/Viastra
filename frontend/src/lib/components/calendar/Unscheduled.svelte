<script lang="ts">
	import { listTasks, type Task } from '#lib/api/tasks.js';
	import PagedList from '#lib/components/PagedList.svelte';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { getBoard } from '#lib/calendar/board.js';
	import type { Source } from '#lib/calendar/drag.svelte.js';
	import type { Slot } from '#lib/calendar/moves.js';
	import type { View } from '#lib/calendar/range.js';
	import { formatNearDay, formatShortDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { GoalLookup } from '#lib/tasks/goal-lookup.svelte.js';

	let {
		view,
		hidden,
		lookup,
		draggable,
		onpick,
		ondrop
	}: {
		view: View;
		hidden: readonly string[];
		lookup: GoalLookup;
		/** Whether there is a mouse and something beside it to drop on. */
		draggable: boolean;
		onpick: (task: Task) => void;
		ondrop: (task: Task, slot: Slot) => unknown;
	} = $props();

	const board = getBoard();

	async function load(cursor: string | undefined, signal: AbortSignal) {
		const { tasks, nextCursor } = await listTasks(
			{ unscheduled: true, limit: 20, cursor },
			{ signal }
		);
		void lookup.load(tasks, signal);
		return { items: tasks, nextCursor };
	}

	const areaIdOf = (task: Task) => lookup.areaIdOf(task) ?? '';
	const isShown = (task: Task) => lookup.isLoading(task) || !hidden.includes(areaIdOf(task));

	const sourceOf = (task: Task): Source => ({
		title: task.title,
		areaId: areaIdOf(task) || null,
		length: 60,
		accepts: (place) => place !== 'whole'
	});

	const hint = $derived(
		!draggable || view === 'agenda'
			? m.calendar_unscheduled_pick()
			: view === 'month'
				? m.calendar_unscheduled_drag_day()
				: m.calendar_unscheduled_drag_hours()
	);
</script>

<section class="card">
	<h2 class="text-heading">{m.calendar_unscheduled()}</h2>
	<p class="mt-0.5 mb-2.5 text-caption font-medium! text-ink-soft">{hint}</p>
	<PagedList {load} empty={m.calendar_unscheduled_none()}>
		{#snippet row(task: Task)}
			<li
				hidden={!isShown(task)}
				class={{ draggable }}
				{@attach board.drag.move(
					() => sourceOf(task),
					(slot) => ondrop(task, slot)
				)}
			>
				<button
					type="button"
					aria-label={m.calendar_schedule_task({ title: task.title })}
					onclick={() => onpick(task)}
				>
					<AreaIcon area={board.areaOf({ areaId: areaIdOf(task) || null })} />
					<span class="min-w-0">
						<span class="title">{task.title}</span>
						{#if task.plan}
							<span class="note">
								{m.calendar_plan_over({ date: formatNearDay(task.plan.date, board.today) })}
							</span>
						{:else if task.dueDate}
							<span class={['note', { late: task.dueDate < board.today }]}>
								{m.task_due_on({ date: formatShortDay(task.dueDate) })}
							</span>
						{/if}
					</span>
				</button>
			</li>
		{/snippet}
	</PagedList>
	{#if hidden.length > 0}
		<p class="mt-2 text-caption text-ink-soft">{m.calendar_unscheduled_hidden()}</p>
	{/if}
</section>

<style>
	li:not([hidden]) {
		margin-bottom: 0.375rem;
	}
	button {
		display: flex;
		align-items: center;
		gap: 0.625rem;
		width: 100%;
		min-height: 3rem;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-block);
		background: var(--color-raise);
		box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-ink) 14%, transparent);
		text-align: left;
	}
	.title {
		display: block;
		font-size: 0.9375rem;
		font-weight: 600;
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
	.note {
		display: block;
		margin-top: 0.0625rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 550;
	}
	.late {
		color: var(--color-late);
		font-weight: 650;
	}
	button:active {
		background: var(--color-raise-hover);
	}
	@media (hover: hover) and (pointer: fine) {
		.draggable button {
			cursor: grab;
		}
		button:hover {
			box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-ink) 33%, transparent);
		}
	}
</style>
