<script lang="ts">
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { listTasks, type Task, type TaskFilters } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import NewTask from '#lib/components/NewTask.svelte';
	import OpenTasks from '#lib/components/OpenTasks.svelte';
	import PagedList from '#lib/components/PagedList.svelte';
	import TaskRow from '#lib/components/TaskRow.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { currentDay, formatNearDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { goalLookupOf } from '#lib/tasks/goal-lookup.svelte.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const lookup = goalLookupOf(untrack(() => data.user.id));
	const views = ['open', 'completed', 'archived'] as const;
	const labels = {
		open: m.tasks_open,
		completed: m.tasks_completed,
		archived: m.tasks_archived
	};

	// The filters live in the address, so that going back from a task keeps them.
	const view = $derived(views.find((name) => name === page.url.searchParams.get('view')) ?? 'open');
	const areaId = $derived(page.url.searchParams.get('area') ?? '');

	const options = useResource(async (signal) => {
		const [{ areas }, archived, { date }] = await Promise.all([
			listAreas({}, { signal }),
			listAreas({ archived: true }, { signal }),
			getTodayLog({ signal })
		]);
		return { active: areas, all: [...areas, ...archived.areas], today: date };
	});
	const areas = $derived(options.data?.all ?? []);
	let adding = $state(false);

	async function load(cursor: string | undefined, signal: AbortSignal) {
		const status: TaskFilters = view === 'archived' ? { archived: true } : { status: 'completed' };
		const query = { ...status, areaId: areaId || undefined, limit: 50, cursor };
		const { tasks, nextCursor } = await listTasks(query, { signal });
		void lookup.load(tasks, signal);
		return { items: tasks, nextCursor };
	}

	function doneOn({ completedAt }: Task): string[] {
		if (completedAt === null || !options.data) return [];
		const day = currentDay(data.user.timeZone, new Date(completedAt));
		return [m.task_done_on({ date: formatNearDay(day, options.data.today) })];
	}

	function show(change: { view?: string; area?: string }) {
		const query = new URLSearchParams({ view, area: areaId, ...change });
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/tasks')}?${query}`, { replace: true, reset: false });
	}
</script>

{#snippet tabs()}
	<Tabs
		items={views.map((value) => ({ value, label: labels[value]() }))}
		value={view}
		label={m.tasks_filter_status()}
		onchange={(next: string) => show({ view: next })}
	/>
{/snippet}
{#snippet actions()}
	<button
		type="button"
		class="button-solid"
		aria-disabled={!options.data}
		onclick={() => {
			if (options.data) adding = true;
		}}
	>
		<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{m.task_new()}
	</button>
{/snippet}

<PageHeader title={m.nav_tasks()} {tabs} {actions} />

<ErrorNote error={options.error} stale={options.data !== undefined} onretry={options.reload} />
<!-- The height of the filter, so that the list does not move when the areas arrive. -->
<div class="mb-5 min-h-13">
	{#if options.data && options.data.active.length > 0}
		<Tabs
			items={[
				{ value: '', label: m.tasks_all_areas() },
				...options.data.active.map(({ id, name }) => ({ value: id, label: name }))
			]}
			value={areaId}
			label={m.task_area()}
			size="small"
			onchange={(next: string) => show({ area: next })}
		/>
	{/if}
</div>

{#key `${view} ${areaId}`}
	{#if view === 'open'}
		<!-- A tap before the areas are there opens the form as soon as they are. -->
		<OpenTasks {areaId} {areas} userId={data.user.id} onnew={() => (adding = true)} />
	{:else}
		<section class="card max-w-184 bg-paper-strong!">
			<h2 class="sr-only">{labels[view]()}</h2>
			<PagedList {load} empty={m.tasks_empty()}>
				{#snippet row(task: Task)}
					<TaskRow
						item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }}
						color={areas.find(({ id }) => id === lookup.areaIdOf(task))?.color}
						showDue={false}
						details={doneOn(task)}
					/>
				{/snippet}
			</PagedList>
		</section>
	{/if}
{/key}

{#if options.data}
	<NewTask bind:open={adding} areas={options.data.active} today={options.data.today} />
{/if}
