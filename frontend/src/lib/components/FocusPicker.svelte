<script lang="ts">
	import { listTasks, setFocus, type Task } from '#lib/api/tasks.js';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Action, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS } from '#lib/tasks/day.js';
	import Loadable from './Loadable.svelte';
	import TaskRow from './TaskRow.svelte';

	let {
		date,
		focus,
		recurring = [],
		hidden = [],
		action
	}: {
		date: string;
		/** What is chosen for the date now. */
		focus: Task[];
		/** Recurring tasks that fall on the date and are still open. */
		recurring?: Task[];
		/** Tasks that can be chosen elsewhere on the page. */
		hidden?: Task[];
		/** Shared by everything that changes this focus, because each change replaces the whole list. */
		action: Action;
	} = $props();

	let pages = $state(1);
	const tasks = useResource((signal) =>
		collectPages(
			pages,
			(cursor) => listTasks({ status: 'open', limit: 100, cursor }, { signal }),
			(page) => page.tasks
		)
	);

	function choose(task: Task) {
		void action.run(() =>
			setFocus(
				date,
				[...focus, task].map(({ id }) => id)
			)
		);
	}

	function choices(open: Task[]) {
		const taken = [...focus, ...hidden].map(({ id }) => id);
		// Whether a recurring task falls on the date is only known for those that were passed in.
		return [...recurring, ...open.filter((task) => task.recurrenceRule === null)].filter(
			({ id }) => !taken.includes(id)
		);
	}
</script>

<Loadable resource={tasks}>
	{#snippet children({ items, hasMore }: Loaded<typeof tasks>)}
		<ul>
			{#each choices(items) as task (task.id)}
				<TaskRow item={{ task, occurrenceDate: null, status: 'open' }}>
					{#snippet actions()}
						<button
							type="button"
							class="button"
							disabled={action.pending || focus.length >= MAX_FOCUS}
							aria-label={m.focus_add_label({ title: task.title })}
							onclick={() => choose(task)}
						>
							{m.focus_add()}
						</button>
					{/snippet}
				</TaskRow>
			{:else}
				<li class="py-3 text-muted-foreground">{m.focus_pick_empty()}</li>
			{/each}
		</ul>
		{#if hasMore}
			<button type="button" class="button mt-2" disabled={tasks.loading} onclick={() => pages++}>
				{m.load_more()}
			</button>
		{/if}
	{/snippet}
</Loadable>
