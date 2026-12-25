<script lang="ts">
	import { resolve } from '$app/paths';
	import { listAreas } from '#lib/api/areas.js';
	import { getTodayLog, patchDailyLog, type Mood } from '#lib/api/dailylog.js';
	import { getTodaysAffirmation } from '#lib/api/manifesting.js';
	import { getReviewFocus } from '#lib/api/reviews.js';
	import { getTaskDay, setFocus, type Task } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import FocusPicker from '#lib/components/FocusPicker.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import MoodPicker from '#lib/components/MoodPicker.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import QuickTask from '#lib/components/QuickTask.svelte';
	import TaskRow from '#lib/components/TaskRow.svelte';
	import TomorrowFocus from '#lib/components/TomorrowFocus.svelte';
	import { Action, refreshAll, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { watchDay } from '#lib/data/watch-day.js';
	import { addDays, formatDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS, planDay, withFocus, type DayItem } from '#lib/tasks/day.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	// The backend decides which day it is, because the user's day starts at 03:00.
	const today = useResource(async (signal) => {
		const log = await getTodayLog({ signal });
		const day = await getTaskDay(log.date, { signal });
		return { date: log.date, mood: log.mood, day };
	});
	$effect(() =>
		watchDay(
			data.user.timeZone,
			() => today.data?.date,
			() => void refreshAll()
		)
	);
	const extras = useResource(async (signal) => {
		const [{ areas }, { affirmation }, { week }] = await Promise.all([
			listAreas({}, { signal }),
			getTodaysAffirmation({ signal }),
			getReviewFocus({ signal })
		]);
		return { areas, affirmation: affirmation?.content, weekFocus: week?.focus };
	});

	const focusAction = new Action();
	const moodAction = new Action();
	let picking = $state(false);
	let planning = $state(false);

	const areaName = ({ areaId }: Task) => extras.data?.areas.find(({ id }) => id === areaId)?.name;

	function saveFocus(date: string, tasks: Task[]) {
		void focusAction.run(async () => {
			const saved = await setFocus(
				date,
				tasks.map(({ id }) => id)
			);
			if (today.data) today.data = { ...today.data, day: withFocus(today.data.day, saved) };
		});
	}

	function saveMood(date: string, mood: Mood | null) {
		void moodAction.run(() => patchDailyLog(date, { mood }));
	}
</script>

{#snippet addable(date: string, focus: Task[], items: DayItem[])}
	<ul class="mt-2">
		{#each items as item (item.task.id)}
			<TaskRow {item} areaName={areaName(item.task)} skippable>
				{#snippet actions()}
					{#if item.status === 'open'}
						<button
							type="button"
							class="button"
							disabled={focus.length >= MAX_FOCUS}
							aria-disabled={focusAction.pending}
							aria-label={m.focus_add_label({ title: item.task.title })}
							onclick={() => saveFocus(date, [...focus, item.task])}
						>
							{m.focus_add()}
						</button>
					{/if}
				{/snippet}
			</TaskRow>
		{/each}
	</ul>
{/snippet}

<div class="max-w-2xl">
	<PageTitle title={m.nav_today()} />
	<Loadable resource={today}>
		{#snippet children({ date, mood, day }: Loaded<typeof today>)}
			{const plan = $derived(planDay(day))}
			<p class="mt-1 text-muted-foreground">{formatDay(date)}</p>

			<section class="mt-8">
				<h2 class="text-lg font-semibold">{m.today_focus()}</h2>
				{#if plan.focus.length > 0}
					<p class="text-sm text-muted-foreground">
						{m.today_focus_count({
							done: plan.focus.filter(({ status }) => status === 'done').length,
							total: plan.focus.length
						})}
					</p>
				{:else}
					<p class="mt-1 text-muted-foreground">{m.today_focus_empty()}</p>
				{/if}
				<ul class="mt-2">
					{#each plan.focus as item (item.task.id)}
						<TaskRow {item} areaName={areaName(item.task)} skippable>
							{#snippet actions()}
								<button
									type="button"
									class="button"
									aria-disabled={focusAction.pending}
									aria-label={m.focus_remove_label({ title: item.task.title })}
									onclick={() =>
										saveFocus(
											date,
											day.focus.filter(({ id }) => id !== item.task.id)
										)}
								>
									{m.focus_remove()}
								</button>
							{/snippet}
						</TaskRow>
					{/each}
				</ul>
				{#if plan.focus.length >= MAX_FOCUS}
					<p class="mt-2 text-sm text-muted-foreground">{m.focus_full()}</p>
				{/if}
				<ErrorNote error={focusAction.error} />
			</section>

			{#if plan.overdue.length > 0}
				<section class="mt-8">
					<h2 class="text-lg font-semibold">{m.today_overdue()}</h2>
					{@render addable(date, day.focus, plan.overdue)}
				</section>
			{/if}

			<section class="mt-8">
				<h2 class="text-lg font-semibold">{m.today_tasks()}</h2>
				{#if plan.open.length > 0}
					{@render addable(date, day.focus, plan.open)}
				{:else}
					<p class="mt-1 text-muted-foreground">{m.today_tasks_empty()}</p>
				{/if}
				<QuickTask dueDate={date} label={m.today_quick_add()} />
				<details class="mt-4" bind:open={picking}>
					<summary class="min-h-11 py-2">{m.focus_pick_other()}</summary>
					{#if picking}
						<FocusPicker
							focus={day.focus}
							hidden={[...plan.overdue, ...plan.open].map(({ task }) => task)}
							pending={focusAction.pending}
							onchoose={(task: Task) => saveFocus(date, [...day.focus, task])}
						/>
					{/if}
				</details>
			</section>

			{#if plan.closed.length > 0}
				<section class="mt-8">
					<h2 class="text-lg font-semibold">{m.today_closed()}</h2>
					{@render addable(date, day.focus, plan.closed)}
				</section>
			{/if}

			<section class="mt-8">
				<h2 class="text-lg font-semibold">{m.today_mood()}</h2>
				<MoodPicker
					value={mood}
					label={m.today_mood()}
					disabled={moodAction.pending}
					onchoose={(chosen: Mood | null) => saveMood(date, chosen)}
				/>
				<ErrorNote error={moodAction.error} />
				<a class="button mt-3" href={resolve('/(app)/log/[date]', { date })}>
					{m.today_write_log()}
				</a>
			</section>

			{#if extras.data?.weekFocus}
				<section class="mt-8">
					<h2 class="text-lg font-semibold">{m.today_week_focus()}</h2>
					<p class="mt-1 wrap-anywhere whitespace-pre-line">{extras.data.weekFocus}</p>
				</section>
			{/if}
			{#if extras.data?.affirmation}
				<section class="mt-8">
					<h2 class="text-lg font-semibold">{m.today_affirmation()}</h2>
					<p class="mt-1 wrap-anywhere whitespace-pre-line">{extras.data.affirmation}</p>
				</section>
			{/if}
			{#if today.error === undefined}
				<ErrorNote error={extras.error} stale={extras.data !== undefined} onretry={extras.reload} />
			{/if}

			<section class="mt-8">
				<details bind:open={planning}>
					<summary class="min-h-11 py-2 font-semibold">
						<h2 class="inline">{m.tomorrow_focus()}</h2>
					</summary>
					{#if planning}
						{#key addDays(date, 1)}
							<TomorrowFocus date={addDays(date, 1)} />
						{/key}
					{/if}
				</details>
			</section>
		{/snippet}
	</Loadable>
</div>
