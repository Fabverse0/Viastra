<script lang="ts">
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import TargetIcon from 'phosphor-svelte/lib/TargetIcon';
	import { untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getTodaysAffirmation } from '#lib/api/manifesting.js';
	import { getReviewFocus } from '#lib/api/reviews.js';
	import { getTaskDay, setFocus, type Task } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import FocusChooser from '#lib/components/FocusChooser.svelte';
	import NewTask from '#lib/components/NewTask.svelte';
	import QuickTask from '#lib/components/QuickTask.svelte';
	import AreaCards from '#lib/components/today/AreaCards.svelte';
	import CalendarCard from '#lib/components/today/CalendarCard.svelte';
	import DayCard from '#lib/components/today/DayCard.svelte';
	import FocusCard from '#lib/components/today/FocusCard.svelte';
	import GoalCard from '#lib/components/today/GoalCard.svelte';
	import LogCard from '#lib/components/today/LogCard.svelte';
	import WeekChart from '#lib/components/today/WeekChart.svelte';
	import TomorrowFocus from '#lib/components/TomorrowFocus.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action, useResource } from '#lib/data/resource.svelte.js';
	import { addDays, currentDay, formatDate, formatWeekday } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { planDay, withFocus } from '#lib/tasks/day.js';
	import { goalLookupOf } from '#lib/tasks/goal-lookup.svelte.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const lookup = goalLookupOf(untrack(() => data.user.id));

	// The backend decides which day it is, because the user's day starts at 03:00.
	const today = useResource(async (signal) => {
		const { date } = await getTodayLog({ signal });
		const day = await getTaskDay(date, { signal });
		void lookup.load(
			[
				...day.focus,
				...day.dueTasks,
				...day.plannedTasks,
				...day.overdueTasks,
				...day.completedTasks,
				...day.occurrences.map(({ task }) => task)
			],
			signal
		);
		return day;
	});
	const extras = useResource(async (signal) => {
		const [{ areas }, archived, { affirmation }, { week }] = await Promise.all([
			listAreas({}, { signal }),
			listAreas({ archived: true }, { signal }),
			getTodaysAffirmation({ signal }),
			getReviewFocus({ signal })
		]);
		return {
			active: areas,
			all: [...areas, ...archived.areas],
			affirmation: affirmation?.content,
			week
		};
	});

	const wide = new MediaQuery('min-width: 48rem');
	const focusAction = new Action();
	let arranging = $state(false);
	let arranged = $state<'today' | 'tomorrow'>('today');
	let adding = $state(false);

	const areas = $derived(extras.data?.all ?? []);
	const areaOf = (task: Task) => areas.find(({ id }) => id === lookup.areaIdOf(task));
	const colorOf = (task: Task) => areaOf(task)?.color ?? 'gray';
	const shownDate = $derived(today.data?.date ?? currentDay(data.user.timeZone));

	function arrange(day: typeof arranged) {
		arranged = day;
		arranging = true;
	}

	function saveFocus(date: string, tasks: Task[]) {
		const ids = tasks.map(({ id }) => id);
		void focusAction.run(
			() => setFocus(date, ids),
			(saved) => {
				if (today.data) today.data = withFocus(today.data, saved);
			}
		);
	}
</script>

{#snippet tabs()}
	<Tabs
		items={[
			{ value: 'today', label: m.nav_today() },
			{ value: 'log', label: m.nav_log() }
		]}
		value="today"
		label={m.log_when()}
		onchange={() => void goto(resolve('/(app)/log'))}
	/>
{/snippet}
{#snippet actions()}
	<button type="button" class="button" onclick={() => arrange('today')}>
		<TargetIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{m.today_arrange()}
	</button>
	<button type="button" class="button-solid" onclick={() => (adding = true)}>
		<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{m.task_new()}
	</button>
{/snippet}

<!-- A phone has the plus in its bar and the choice of the focus in the black card. -->
<PageHeader
	title={formatWeekday(shownDate)}
	detail={formatDate(shownDate)}
	tabs={wide.current ? tabs : undefined}
	actions={wide.current && today.data ? actions : undefined}
/>

<ErrorNote error={today.error} stale={today.data !== undefined} onretry={today.reload} />
{#if today.data}
	{const day = $derived(today.data)}
	{const plan = $derived(planDay(day))}
	{const items = $derived([...plan.overdue, ...plan.open, ...plan.closed])}
	<div class="board">
		<div class="sky"><DayCard user={data.user} {day} {plan} {colorOf} /></div>
		<div class="focus">
			<FocusCard items={plan.focus} date={day.date} {colorOf} onarrange={arrange} />
		</div>
		<div class="calendar">
			{#key day.date}<CalendarCard date={day.date} {areas} />{/key}
		</div>
		<section class="tasks">
			<h2 class="sr-only">{m.today_tasks()}</h2>
			{#if items.length > 0}<AreaCards
					{items}
					date={day.date}
					{areas}
					{areaOf}
					isWaiting={lookup.isLoading}
				/>{/if}
			<!-- On an empty day this is what the page asks for, so it gets the card. -->
			<div class={items.length > 0 ? 'px-1' : 'card bg-paper-strong!'}>
				{#if items.length === 0}
					<p class="text-muted-foreground">
						{plan.focus.length > 0 ? m.today_tasks_empty() : m.today_no_tasks()}
					</p>
				{/if}
				<QuickTask dueDate={day.date} label={m.today_quick_add()} />
			</div>
		</section>
		<div class="log">
			{#key day.date}<LogCard date={day.date} />{/key}
		</div>
		<div class="goal"><GoalCard date={day.date} {areas} /></div>
		<div class="rest">
			<WeekChart date={day.date} />
			{#if today.error === undefined}
				<ErrorNote error={extras.error} stale={extras.data !== undefined} onretry={extras.reload} />
			{/if}
			{#if extras.data?.week}
				{const { focus, periodStart } = $derived(extras.data.week)}
				<section class="px-5 pt-3 md:px-6">
					<h2 class="text-caption text-muted-foreground">{m.today_week_focus()}</h2>
					<p class="mt-1 text-task wrap-anywhere whitespace-pre-line">{focus}</p>
					<a
						class="button-quiet -ml-3"
						href={resolve('/(app)/reviews/[kind]/[date]', {
							kind: 'weekly',
							date: addDays(periodStart, -7)
						})}
					>
						{m.review_focus_source()}
					</a>
				</section>
			{/if}
			{#if extras.data?.affirmation}
				<section class="px-5 pt-3 md:px-6">
					<h2 class="text-caption text-muted-foreground">
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
						<a
							class="-my-3 inline-flex min-h-11 items-center underline underline-offset-4"
							href="{resolve('/(app)/vision')}?view=affirmations"
						>
							{m.today_affirmation()}
						</a>
					</h2>
					<p class="mt-1 text-group wrap-anywhere whitespace-pre-line">
						{extras.data.affirmation}
					</p>
				</section>
			{/if}
		</div>
	</div>

	<Dialog bind:open={arranging} title={m.today_arrange()}>
		<Tabs
			items={[
				{ value: 'today', label: m.nav_today() },
				{ value: 'tomorrow', label: m.task_group_tomorrow() }
			]}
			value={arranged}
			label={m.today_which_day()}
			size="small"
			fill
			onchange={(next: typeof arranged) => (arranged = next)}
		/>
		{#if arranged === 'today'}
			<FocusChooser
				today={day.date}
				focus={day.focus}
				first={[...plan.overdue, ...plan.open].map(({ task }) => task)}
				empty={m.today_focus_hint()}
				action={focusAction}
				onsave={(focus: Task[]) => saveFocus(day.date, focus)}
			/>
		{:else}
			{#key addDays(day.date, 1)}<TomorrowFocus date={addDays(day.date, 1)} />{/key}
		{/if}
	</Dialog>
	<NewTask
		bind:open={adding}
		areas={extras.data?.active ?? []}
		today={day.date}
		dueDate={day.date}
	/>
{:else if today.error === undefined}
	<!-- Holds the place of the two cards that come first. -->
	<div class="board" aria-busy="true">
		<p class="card sky min-h-67" role="status">{m.loading()}</p>
		<div class="focus card-ink min-h-60 md:min-h-90.5"></div>
	</div>
{/if}

<style>
	.board {
		display: grid;
		gap: 0.625rem;
	}
	.board > * {
		min-width: 0;
	}
	.sky > :global(*),
	.calendar > :global(*),
	.log > :global(*) {
		height: 100%;
	}
	.sky {
		grid-area: sky;
	}
	.focus {
		grid-area: focus;
	}
	.calendar {
		grid-area: calendar;
	}
	.tasks {
		grid-area: tasks;
	}
	.log {
		grid-area: log;
	}
	.goal {
		grid-area: goal;
	}
	.rest {
		grid-area: rest;
	}
	/* The order of a phone is the order in the page. */
	.board {
		grid-template-areas: 'sky' 'focus' 'calendar' 'tasks' 'log' 'goal' 'rest';
		grid-template-columns: minmax(0, 1fr);
	}
	@media (width >= 48rem) {
		.board {
			gap: 0.875rem;
			grid-template-areas: 'sky sky' 'focus tasks' 'calendar log' 'goal goal' 'rest rest';
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (width >= 68rem) {
		.board {
			grid-template-areas: 'sky sky calendar' 'focus tasks log' 'focus tasks rest' 'goal goal rest';
			grid-template-rows: auto auto auto 1fr;
			grid-template-columns: repeat(3, minmax(0, 1fr));
		}
	}
</style>
