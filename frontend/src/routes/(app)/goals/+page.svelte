<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { createGoal, listGoals, type GoalFilters } from '#lib/api/goals.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import GoalFields from '#lib/components/GoalFields.svelte';
	import GoalProgress from '#lib/components/GoalProgress.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { errorText } from '#lib/errors.js';
	import { choosableAreas, groupByArea, listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel, statusLabels } from '#lib/goals/describe.js';
	import { emptyGoalForm, newGoal, type GoalForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';

	const views: Record<string, { label: () => string; query: GoalFilters }> = {
		active: { label: statusLabels.active, query: { status: 'active' } },
		paused: { label: statusLabels.paused, query: { status: 'paused' } },
		completed: { label: statusLabels.completed, query: { status: 'completed' } },
		cancelled: { label: statusLabels.cancelled, query: { status: 'cancelled' } },
		archived: { label: m.tasks_archived, query: { archived: true } }
	};
	// The filter lives in the address, so that going back from a goal keeps it.
	const view = $derived.by(() => {
		const name = page.url.searchParams.get('view') ?? '';
		return Object.hasOwn(views, name) ? name : 'active';
	});

	const list = useResource(async (signal) => {
		const shown = view;
		const [{ goals }, areas, { date }] = await Promise.all([
			listGoals(views[shown].query, { signal }),
			listAllAreas({ signal }),
			getTodayLog({ signal })
		]);
		return { shown, groups: groupByArea(goals, areas), areas, today: date };
	});

	const action = new Action();
	let form = $state<GoalForm>();
	let created = $state(false);
	const typed = $derived(!!form && (form.title.trim() !== '' || form.description.trim() !== ''));
	guardUnsaved(() => typed);

	function show(name: string) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/goals')}?view=${name}`, { replace: true, reset: false });
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		const sent = form;
		if (!sent) return;
		created = false;
		created = await action.run(() => createGoal(newGoal(sent)));
		if (created && list.data) form = emptyGoalForm(list.data.today);
	}
</script>

<div class="max-w-2xl">
	<PageTitle title={m.nav_goals()} />
	<Loadable resource={list}>
		{#snippet children({ shown, groups, areas, today }: Loaded<typeof list>)}
			<details
				class="mt-4"
				ontoggle={(event) => {
					if (event.currentTarget.open) form ??= emptyGoalForm(today);
				}}
			>
				<summary class="min-h-11 py-2 font-semibold">{m.goal_new()}</summary>
				{#if form}
					<form onsubmit={create} class="border-b pb-6">
						<fieldset disabled={action.pending} class="min-w-0">
							<GoalFields bind:form areas={choosableAreas(areas, '')} />
						</fieldset>
						<button class="button mt-4 aria-disabled:opacity-60" aria-disabled={action.pending}>
							{action.pending ? m.saving() : m.goal_create()}
						</button>
						<p role="status" class="mt-2">{created && !typed ? m.saved() : ''}</p>
						<ErrorNote error={action.error} />
					</form>
				{/if}
			</details>
			<a
				class="inline-flex min-h-11 items-center underline underline-offset-4"
				href={resolve('/(app)/goals/import')}
			>
				{m.goals_import()}
			</a>

			<div class="mt-4 max-w-xs">
				<label for="goals-view">{m.tasks_filter_status()}</label>
				<select
					id="goals-view"
					class="field"
					value={view}
					onchange={(event) => show(event.currentTarget.value)}
				>
					{#each Object.entries(views) as [name, { label }] (name)}
						<option value={name}>{label()}</option>
					{/each}
				</select>
			</div>

			<div aria-busy={list.loading}>
				{#if shown !== view}
					<!-- Goals of the previous filter would look like the answer to this one. -->
					<p class="mt-6 text-muted-foreground">
						{list.error === undefined ? m.loading() : errorText(list.error)}
					</p>
				{:else}
					{#each groups as { area, goals } (area?.id)}
						<section class="mt-8">
							<h2 class="text-lg font-semibold wrap-anywhere">
								{area ? areaLabel(area) : m.goals_unknown_area()}
							</h2>
							<ul>
								{#each goals as goal (goal.id)}
									<li class="border-b py-3">
										<a
											class="font-semibold wrap-anywhere underline-offset-4 hover:underline"
											href={resolve('/(app)/goals/[id]', { id: goal.id })}
										>
											{goal.title}
										</a>
										<span class="text-sm text-muted-foreground">
											{m.goal_until({ date: formatShortDay(goal.endDate) })}
										</span>
										<GoalProgress {goal} />
									</li>
								{/each}
							</ul>
						</section>
					{:else}
						<p class="mt-6 text-muted-foreground">{m.goals_empty()}</p>
					{/each}
				{/if}
			</div>
		{/snippet}
	</Loadable>
</div>
