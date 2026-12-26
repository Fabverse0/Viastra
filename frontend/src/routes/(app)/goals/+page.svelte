<script lang="ts">
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { User } from '#lib/api/auth.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import {
		createGoal,
		getGoal,
		listGoals,
		type Goal,
		type GoalDetail,
		type GoalFilters
	} from '#lib/api/goals.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import GoalFields from '#lib/components/GoalFields.svelte';
	import GoalFront from '#lib/components/GoalFront.svelte';
	import GoalStatus from '#lib/components/GoalStatus.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Ring from '#lib/components/ui/Ring.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatShortDay } from '#lib/dates.js';
	import { errorText } from '#lib/errors.js';
	import { choosableAreas, groupByArea, listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel, describeProgress, statusLabels } from '#lib/goals/describe.js';
	import { draftGoal, newGoal, type GoalForm } from '#lib/goals/form.js';
	import { byAttention, planStatus } from '#lib/goals/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';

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

	const { timeZone } = $derived(page.data.user as User);

	const list = useResource(async (signal) => {
		const shown = view;
		const [{ goals }, areas, { date: today }] = await Promise.all([
			listGoals(views[shown].query, { signal }),
			listAllAreas({ signal }),
			getTodayLog({ signal })
		]);
		const first = shown === 'active' ? byAttention(goals, today, timeZone).at(0) : undefined;
		// Only the ring needs the milestones, so the list does not fail without them.
		const front: GoalDetail | undefined =
			first && (await getGoal(first.id, { signal }).catch(() => ({ ...first, milestones: [] })));
		const groups = groupByArea(
			goals.filter(({ id }) => id !== first?.id),
			areas
		);
		return { shown, goals, front, groups, areas, today };
	});
	const detail = $derived.by(() => {
		if (list.data?.shown !== 'active' || view !== 'active') return undefined;
		const { goals, today } = list.data;
		if (goals.length === 0) return undefined;
		const plans = goals.map((goal) => planStatus(goal, today, timeZone));
		const behind = plans.filter((plan) => plan === 'behind').length;
		const attention = plans.filter((plan) => plan === 'attention').length;
		const parts = [
			m.goals_running({ count: goals.length }),
			behind > 0 && m.goals_count_behind({ count: behind }),
			attention > 0 && m.goals_count_attention({ count: attention })
		];
		return `${parts.filter((part) => part !== false).join(', ')}.`;
	});

	const action = new Action();
	/** Outside the dialog, so that closing it does not lose what was typed. */
	let form = $state<GoalForm>();
	let adding = $state(false);
	guardUnsaved(() => !!form && (form.title.trim() !== '' || form.description.trim() !== ''));

	function openForm() {
		form = draftGoal(form, list.data?.today, timeZone);
		adding = true;
	}

	function show(name: string) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/goals')}?view=${name}`, { replace: true, reset: false });
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		const sent = form;
		if (!sent || !(await action.run(() => createGoal(newGoal(sent))))) return;
		form = undefined;
		adding = false;
		toast.show({ text: m.goal_created({ title: sent.title.trim() }) });
	}
</script>

{#snippet row(goal: Goal, today: string)}
	<li>
		<a
			class="group flex min-h-14 items-center gap-3.5 py-2"
			href={resolve('/(app)/goals/[id]', { id: goal.id })}
		>
			<Ring progress={goal.progress} label="" compact />
			<span class="min-w-0 flex-1">
				<span
					class="block text-task wrap-anywhere underline-offset-4 pointer-fine:group-hover:underline"
				>
					{goal.title}
				</span>
				<span class="block text-caption wrap-anywhere text-ink-soft">
					{describeProgress(goal)}, {m.goal_until({ date: formatShortDay(goal.endDate) })}
				</span>
				{#if view === 'archived' || planStatus(goal, today, timeZone)}
					<span class="mt-1 block"><GoalStatus {goal} {today} brief /></span>
				{/if}
			</span>
		</a>
	</li>
{/snippet}

<PageHeader title={m.nav_goals()} {detail}>
	{#snippet actions()}
		<a class="button" href={resolve('/(app)/goals/import')}>{m.goals_import()}</a>
		<button type="button" class="button-solid" onclick={openForm}>
			<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
			{m.goal_new()}
		</button>
	{/snippet}
	{#snippet tabs()}
		<div class="flex flex-col items-start gap-3">
			<SectionTabs section="goals" value="goals" />

			<Tabs
				items={Object.entries(views).map(([value, { label }]) => ({ value, label: label() }))}
				value={view}
				label={m.tasks_filter_status()}
				size="small"
				onchange={show}
			/>
		</div>
	{/snippet}
</PageHeader>

<Loadable resource={list}>
	{#snippet children({ shown, goals, front, groups, areas, today }: Loaded<typeof list>)}
		<div aria-busy={list.loading}>
			{#if shown !== view}
				<!-- Goals of the previous filter would look like the answer to this one. -->
				<p class="card text-ink-soft">
					{list.error === undefined ? m.loading() : errorText(list.error)}
				</p>
			{:else if goals.length === 0}
				<div class="card">
					<EmptyState text={m.goals_empty()}>
						{#if view === 'active'}
							<button type="button" class="button" onclick={openForm}>{m.goal_create()}</button>
						{/if}
					</EmptyState>
				</div>
			{:else}
				<div class="grid gap-3.5">
					{#if front}
						<GoalFront goal={front} area={areas.find(({ id }) => id === front.areaId)} {today} />
					{/if}
					{#if groups.length > 0}
						<div
							class={[
								'card grid min-w-0 gap-x-10 gap-y-6 md:grid-cols-2',
								groups.length > 2 && 'xl:grid-cols-3'
							]}
						>
							{#each groups as { area, goals } (area?.id)}
								<section class="min-w-0">
									<h2 class="mb-1 text-base">
										<AreaLabel
											area={area
												? { ...area, name: areaLabel(area) }
												: { name: m.goals_unknown_area(), icon: 'circle', color: 'gray' }}
										/>
									</h2>
									<ul>
										{#each goals as goal (goal.id)}{@render row(goal, today)}{/each}
									</ul>
								</section>
							{/each}
						</div>
					{/if}
				</div>
			{/if}
		</div>
	{/snippet}
</Loadable>

<Dialog bind:open={adding} title={m.goal_new()}>
	<ErrorNote error={list.data ? undefined : list.error} onretry={list.reload} />
	{#if form}
		<form onsubmit={create}>
			<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
				<GoalFields
					bind:form
					areas={list.data || list.error !== undefined
						? choosableAreas(list.data?.areas ?? [], '')
						: undefined}
				/>
			</fieldset>
			<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
				{action.pending ? m.saving() : m.goal_create()}
			</button>
			<ErrorNote error={action.error} />
		</form>
	{/if}
</Dialog>
