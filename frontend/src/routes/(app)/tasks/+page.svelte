<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { createTask, listTasks, type TaskFilters } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import TaskFields from '#lib/components/TaskFields.svelte';
	import TaskRow from '#lib/components/TaskRow.svelte';
	import { collectPages } from '#lib/data/pages.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { emptyTaskForm, newTask, type TaskForm } from '#lib/tasks/form.js';

	const views: Record<string, { label: () => string; query: TaskFilters }> = {
		open: { label: m.tasks_open, query: { status: 'open' } },
		completed: { label: m.tasks_completed, query: { status: 'completed' } },
		archived: { label: m.tasks_archived, query: { archived: true } }
	};

	// The filters live in the address, so that going back from a task keeps them.
	const view = $derived.by(() => {
		const name = page.url.searchParams.get('view') ?? '';
		return Object.hasOwn(views, name) ? name : 'open';
	});
	const areaId = $derived(page.url.searchParams.get('area') ?? '');
	let pages = $state(1);

	const tasks = useResource((signal) => {
		const query = { ...views[view].query, areaId: areaId || undefined, limit: 50 };
		return collectPages(
			pages,
			(cursor) => listTasks({ ...query, cursor }, { signal }),
			(one) => one.tasks
		);
	});
	const options = useResource(async (signal) => {
		const [{ areas }, { date }] = await Promise.all([
			listAreas({}, { signal }),
			getTodayLog({ signal })
		]);
		return { areas, today: date };
	});

	const action = new Action();
	let form = $state<TaskForm>();
	let created = $state(false);
	guardUnsaved(() => !!form && (form.title.trim() !== '' || form.notes.trim() !== ''));

	function filter(name: 'view' | 'area', value: string) {
		pages = 1;
		const query = new URLSearchParams({ view, area: areaId, [name]: value });
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/tasks')}?${query}`, { replace: true, reset: false });
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		const sent = form;
		if (!sent) return;
		created = false;
		created = await action.run(() => createTask(newTask(sent)));
		if (created && options.data) form = emptyTaskForm(options.data.today);
	}
</script>

<div class="max-w-2xl">
	<PageTitle title={m.nav_tasks()} />

	<ErrorNote
		error={options.error}
		stale={options.data !== undefined}
		onretry={() => void options.reload()}
	/>
	{#if options.data}
		{const { areas, today } = $derived(options.data)}
		<details
			class="mt-4"
			ontoggle={(event) => {
				if (event.currentTarget.open) form ??= emptyTaskForm(today);
			}}
		>
			<summary class="min-h-11 py-2 font-semibold">{m.task_new()}</summary>
			{#if form}
				<form onsubmit={create} class="border-b pb-6">
					<fieldset disabled={action.pending} class="min-w-0">
						<TaskFields bind:form {areas} />
						<button class="button mt-4">
							{action.pending ? m.saving() : m.task_create()}
						</button>
					</fieldset>
					<p role="status" class="mt-2">{created ? m.saved() : ''}</p>
					<ErrorNote error={action.error} />
				</form>
			{/if}
		</details>
	{/if}

	<div class="mt-4 grid gap-4 sm:grid-cols-2">
		<div>
			<label for="tasks-view">{m.tasks_filter_status()}</label>
			<select
				id="tasks-view"
				class="field"
				value={view}
				onchange={(event) => filter('view', event.currentTarget.value)}
			>
				{#each Object.entries(views) as [name, { label }] (name)}
					<option value={name}>{label()}</option>
				{/each}
			</select>
		</div>
		<div>
			<label for="tasks-area">{m.task_area()}</label>
			<select
				id="tasks-area"
				class="field"
				value={areaId}
				onchange={(event) => filter('area', event.currentTarget.value)}
			>
				<option value="">{m.tasks_all_areas()}</option>
				{#each options.data?.areas ?? [] as area (area.id)}
					<option value={area.id}>{area.name}</option>
				{/each}
			</select>
		</div>
	</div>

	<section class="mt-6">
		<h2 class="sr-only">{views[view].label()}</h2>
		<Loadable resource={tasks}>
			{#snippet children({ items, hasMore }: Loaded<typeof tasks>)}
				<ul aria-busy={tasks.loading}>
					{#each items as task (task.id)}
						<TaskRow
							item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }}
							areaName={options.data?.areas.find(({ id }) => id === task.areaId)?.name}
						/>
					{:else}
						<li class="py-3 text-muted-foreground">{m.tasks_empty()}</li>
					{/each}
				</ul>
				{#if hasMore}
					<button
						type="button"
						class="button mt-4"
						disabled={tasks.loading}
						onclick={() => pages++}
					>
						{m.load_more()}
					</button>
				{/if}
			{/snippet}
		</Loadable>
	</section>
</div>
