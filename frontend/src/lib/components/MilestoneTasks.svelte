<script lang="ts">
	import { listTasks, type Task } from '#lib/api/tasks.js';
	import { m } from '#lib/paraglide/messages.js';
	import PagedList from './PagedList.svelte';
	import QuickTask from './QuickTask.svelte';
	import TaskRow from './TaskRow.svelte';

	let {
		milestoneId,
		editable
	}: {
		milestoneId: string;
		/** False for a goal in the archive, which gets no new tasks. */
		editable: boolean;
	} = $props();

	async function load(cursor: string | undefined, signal: AbortSignal) {
		const { tasks, nextCursor } = await listTasks({ milestoneId, limit: 50, cursor }, { signal });
		return { items: tasks, nextCursor };
	}
</script>

<PagedList {load} empty={m.milestone_tasks_empty()}>
	{#snippet row(task: Task)}
		<TaskRow item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }} />
	{/snippet}
</PagedList>
{#if editable}
	<QuickTask {milestoneId} label={m.milestone_task_add()} />
{/if}
