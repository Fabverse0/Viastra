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
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { addDays, formatDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS, planDay, type DayItem } from '#lib/tasks/day.js';

	// The backend decides which day it is, because the user's day starts at 03:00.
	const today = useResource(async (signal) => {
		const log = await getTodayLog({ signal });
		const day = await getTaskDay(log.date, { signal });
		return { date: log.date, mood: log.mood, plan: planDay(day) };
	});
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

	function saveFocus(date: string, items: DayItem[]) {
		void focusAction.run(() =>
			setFocus(
				date,
				items.map(({ task }) => task.id)
			)
		);
	}

	function saveMood(date: string, mood: Mood | null) {
		void moodAction.run(() => patchDailyLog(date, { mood }));
	}
</script>

{#snippet addable(date: string, focus: DayItem[], items: DayItem[])}
	<ul class="mt-2">
		{#each items as item (item.task.id)}
			<TaskRow {item} areaName={areaName(item.task)} skippable>
				{#snippet actions()}
					{#if item.status === 'open'}
						<button
							type="button"
							class="button"
							disabled={focusAction.pending || focus.length >= MAX_FOCUS}
							aria-label={m.focus_add_label({ title: item.task.title })}
							onclick={() => saveFocus(date, [...focus, item])}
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
		{#snippet children({ date, mood, plan }: Loaded<typeof today>)}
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
									disabled={focusAction.pending}
									aria-label={m.focus_remove_label({ title: item.task.title })}
									onclick={() =>
										saveFocus(
											date,
											plan.focus.filter((other) => other !== item)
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
					{@render addable(date, plan.focus, plan.overdue)}
				</section>
			{/if}

			<section class="mt-8">
				<h2 class="text-lg font-semibold">{m.today_tasks()}</h2>
				{#if plan.open.length > 0}
					{@render addable(date, plan.focus, plan.open)}
				{:else}
					<p class="mt-1 text-muted-foreground">{m.today_tasks_empty()}</p>
				{/if}
				<QuickTask dueDate={date} label={m.today_quick_add()} />
				<details class="mt-4" bind:open={picking}>
					<summary class="min-h-11 py-2">{m.focus_pick_other()}</summary>
					{#if picking}
						<FocusPicker
							{date}
							focus={plan.focus.map(({ task }) => task)}
							hidden={[...plan.overdue, ...plan.open].map(({ task }) => task)}
							action={focusAction}
						/>
					{/if}
				</details>
			</section>

			{#if plan.closed.length > 0}
				<section class="mt-8">
					<h2 class="text-lg font-semibold">{m.today_closed()}</h2>
					{@render addable(date, plan.focus, plan.closed)}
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
				<ErrorNote
					error={extras.error}
					stale={extras.data !== undefined}
					onretry={() => void extras.reload()}
				/>
			{/if}

			<details class="mt-8" bind:open={planning}>
				<summary class="min-h-11 py-2 font-semibold">{m.tomorrow_focus()}</summary>
				{#if planning}
					<TomorrowFocus date={addDays(date, 1)} />
				{/if}
			</details>
		{/snippet}
	</Loadable>
</div>
