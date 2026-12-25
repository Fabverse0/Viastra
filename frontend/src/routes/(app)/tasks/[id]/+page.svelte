<script lang="ts">
	import { resolve } from '$app/paths';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getTask } from '#lib/api/tasks.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import TaskEditor from '#lib/components/TaskEditor.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();

	const detail = useResource(
		async (signal) => {
			const [task, { areas }, archived, { date }] = await Promise.all([
				getTask(params.id, { signal }),
				listAreas({}, { signal }),
				listAreas({ archived: true }, { signal }),
				getTodayLog({ signal })
			]);
			return { task, areas, archivedAreas: archived.areas, today: date };
		},
		() => params.id
	);
</script>

<div class="max-w-2xl">
	<a
		class="inline-flex min-h-11 items-center underline underline-offset-4"
		href={resolve('/(app)/tasks')}
	>
		{m.task_back()}
	</a>
	<PageTitle title={detail.data?.task.title ?? m.task_detail_title()} />
	<Loadable resource={detail}>
		{#snippet children({ task, areas, archivedAreas, today }: Loaded<typeof detail>)}
			{#key task.id}
				<TaskEditor {task} {areas} {archivedAreas} {today} />
			{/key}
		{/snippet}
	</Loadable>
</div>
