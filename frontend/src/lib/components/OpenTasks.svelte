<script lang="ts">
	import { untrack } from 'svelte';
	import type { Area } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getTaskDay, listTasks, type Task } from '#lib/api/tasks.js';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { dayItemKey, type DayItem } from '#lib/tasks/day.js';
	import { goalLookupOf } from '#lib/tasks/goal-lookup.svelte.js';
	import { groupByDate, withDay } from '#lib/tasks/groups.js';
	import { Places, settling, withHeld } from '#lib/tasks/settling.svelte.js';
	import Loadable from './Loadable.svelte';
	import LoadMore from './LoadMore.svelte';
	import ShowMore from './ShowMore.svelte';
	import TaskLine from './TaskLine.svelte';
	import AreaLabel from './ui/AreaLabel.svelte';
	import EmptyState from './ui/EmptyState.svelte';

	let {
		areaId,
		areas,
		userId,
		onnew
	}: {
		/** Empty for all of them. */
		areaId: string;
		areas: Area[];
		userId: string;
		onnew: () => void;
	} = $props();

	const lookup = goalLookupOf(untrack(() => userId));
	const { slide } = settling;
	const places = new Places();
	let pages = $state(1);
	let list = $state<HTMLElement>();

	// A large page, because groups by date say something only about what is loaded.
	const tasks = useResource(async (signal) => {
		const loading = collectPages(
			pages,
			(cursor) =>
				listTasks({ status: 'open', areaId: areaId || undefined, limit: 100, cursor }, { signal }),
			(page) => page.tasks
		);
		const [day, open] = await Promise.all([
			getTodayLog({ signal }).then(({ date }) => getTaskDay(date, { signal })),
			loading
		]);
		void lookup.load(
			withDay(open.items, day, () => true),
			signal
		);
		return { ...open, day };
	});

	const areaOf = (task: Task) => areas.find(({ id }) => id === lookup.areaIdOf(task));

	function columnsOf({ items, day }: Loaded<typeof tasks>) {
		const belongs = (task: Task) => !areaId || lookup.areaIdOf(task) === areaId;
		const held = withHeld(withDay(items, day, belongs), settling.items, ({ task }) =>
			belongs(task)
		);
		// An occurrence that was just ticked stays under today for a moment too.
		const occurrences = day.occurrences.map((one) =>
			settling.has(dayItemKey({ task: one.task, occurrenceDate: one.date }))
				? { ...one, status: 'open' as const }
				: one
		);
		return groupByDate(
			places.keep(held, ({ id }) => id, settling.holdsTask),
			{ ...day, occurrences }
		);
	}

	function detailsOf(task: Task, focus: Task[]): string[] {
		const goal = lookup.goalOf(task);
		// Holds the place of the line until the name of the goal is there.
		if (lookup.isLoading(task)) return ['\u00a0'];
		return [
			...(focus.some(({ id }) => id === task.id) ? [m.today_focus()] : []),
			...(goal ? [m.task_of_goal({ title: goal.title })] : [])
		];
	}
</script>

<Loadable resource={tasks}>
	{#snippet children(data: Loaded<typeof tasks>)}
		<div class="columns" bind:this={list} aria-busy={tasks.loading}>
			{#each columnsOf(data) as column (column[0].key)}
				<div class="min-w-0 space-y-6">
					{#each column as { key, title, late, items } (key)}
						<section>
							<div class="mb-2.5 flex items-baseline justify-between gap-3 px-1">
								<h2 class={['text-group', late && 'text-late']}>{title}</h2>
								<p class="text-caption text-muted-foreground tabular-nums">{items.length}</p>
							</div>
							<ShowMore {items} limit={8}>
								{#snippet children(shown: DayItem[])}
									<ul class="space-y-2">
										{#each shown as item (dayItemKey(item))}
											{const area = $derived(areaOf(item.task))}
											<li animate:slide class="task">
												<div class="min-h-5 text-caption">
													{#if !lookup.isLoading(item.task)}<AreaLabel {area} />{/if}
												</div>
												<TaskLine
													{item}
													color={area?.color}
													today={data.day.date}
													showDue={false}
													skippable
													details={detailsOf(item.task, data.day.focus)}
												/>
											</li>
										{/each}
									</ul>
								{/snippet}
							</ShowMore>
						</section>
					{/each}
				</div>
			{:else}
				<div class="card">
					<EmptyState text={m.tasks_empty()}>
						<button type="button" class="button" onclick={onnew}>{m.task_create()}</button>
					</EmptyState>
				</div>
			{/each}
		</div>
		{#if data.hasMore}
			<div class="mt-4"><LoadMore resource={tasks} {list} onmore={() => pages++} /></div>
		{/if}
	{/snippet}
</Loadable>

<style>
	.columns {
		display: grid;
		gap: 1.5rem 0.875rem;
		align-items: start;
	}
	@media (width >= 48rem) {
		.columns {
			grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
		}
	}
	.task {
		padding: 0.75rem 0.5rem 0.5rem 1rem;
		border-radius: 1.25rem;
		background: var(--color-paper-strong);
		box-shadow: var(--shadow-card);
	}
</style>
