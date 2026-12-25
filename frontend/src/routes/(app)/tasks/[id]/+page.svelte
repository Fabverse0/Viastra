<script lang="ts">
	import ArrowLeftIcon from 'phosphor-svelte/lib/ArrowLeftIcon';
	import { resolve } from '$app/paths';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getTask } from '#lib/api/tasks.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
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

<div>
	<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/tasks')}>
		<ArrowLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{m.task_back()}
	</a>
	<PageHeader title={detail.data?.task.title ?? m.task_detail_title()} />
	<Loadable resource={detail}>
		{#snippet children({ task, areas, archivedAreas, today }: Loaded<typeof detail>)}
			{#key task.id}
				<TaskEditor {task} {areas} {archivedAreas} {today} />
			{/key}
		{/snippet}
	</Loadable>
</div>
