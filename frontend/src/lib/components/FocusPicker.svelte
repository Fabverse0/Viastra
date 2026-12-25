<script lang="ts">
	import { listTasks, type Task } from '#lib/api/tasks.js';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS } from '#lib/tasks/day.js';
	import Loadable from './Loadable.svelte';
	import LoadMore from './LoadMore.svelte';
	import TaskRow from './TaskRow.svelte';

	let {
		today,
		focus,
		first = [],
		pending,
		onchoose
	}: {
		/** The current day, to name late tasks. */
		today: string;
		/** What is chosen for the date now. */
		focus: Task[];
		/** Offered before the others. Recurring tasks are only offered here, on a day they fall on. */
		first?: Task[];
		/** Whether this focus is being changed. */
		pending: boolean;
		onchoose: (task: Task) => void;
	} = $props();

	let list = $state<HTMLElement>();
	let pages = $state(1);
	const tasks = useResource((signal) =>
		collectPages(
			pages,
			(cursor) => listTasks({ status: 'open', limit: 100, cursor }, { signal }),
			(page) => page.tasks
		)
	);

	function choices(open: Task[]) {
		const all = [...first, ...open.filter((task) => task.recurrenceRule === null)];
		return all.filter(
			({ id }, index) =>
				!focus.some((task) => task.id === id) && all.findIndex((task) => task.id === id) === index
		);
	}
</script>

<Loadable resource={tasks}>
	{#snippet children({ items, hasMore }: Loaded<typeof tasks>)}
		<ul bind:this={list}>
			{#each choices(items) as task (task.id)}
				<TaskRow item={{ task, occurrenceDate: null, status: 'open' }} completable={false} {today}>
					{#snippet actions()}
						<button
							type="button"
							class="button shrink-0"
							disabled={focus.length >= MAX_FOCUS}
							aria-disabled={pending}
							aria-label={m.focus_add_label({ title: task.title })}
							onclick={() => onchoose(task)}
						>
							{m.focus_add()}
						</button>
					{/snippet}
				</TaskRow>
			{:else}
				{#if !hasMore}
					<li class="py-3 text-muted-foreground">{m.focus_pick_empty()}</li>
				{/if}
			{/each}
		</ul>
		{#if hasMore}
			<div class="mt-2"><LoadMore resource={tasks} {list} onmore={() => pages++} /></div>
		{/if}
	{/snippet}
</Loadable>
