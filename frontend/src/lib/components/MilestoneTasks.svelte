<script lang="ts">
	import { listTasks } from '#lib/api/tasks.js';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import Loadable from './Loadable.svelte';
	import QuickTask from './QuickTask.svelte';
	import TaskRow from './TaskRow.svelte';

	let { milestoneId }: { milestoneId: string } = $props();

	let pages = $state(1);
	const tasks = useResource((signal) =>
		collectPages(
			pages,
			(cursor) => listTasks({ milestoneId, limit: 50, cursor }, { signal }),
			(page) => page.tasks
		)
	);
</script>

<Loadable resource={tasks}>
	{#snippet children({ items, hasMore }: Loaded<typeof tasks>)}
		<ul>
			{#each items as task (task.id)}
				<TaskRow
					item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }}
				/>
			{:else}
				<li class="py-2 text-muted-foreground">{m.milestone_tasks_empty()}</li>
			{/each}
		</ul>
		{#if hasMore}
			<button type="button" class="button mt-4" disabled={tasks.loading} onclick={() => pages++}>
				{m.load_more()}
			</button>
		{/if}
	{/snippet}
</Loadable>
<QuickTask {milestoneId} label={m.milestone_task_add()} />
