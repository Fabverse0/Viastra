<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import { MediaQuery } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { getDailyLog, getTodayLog, listDailyLogs } from '#lib/api/dailylog.js';
	import { getTaskDay } from '#lib/api/tasks.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import {
		addDays,
		currentDay,
		formatClock,
		formatDate,
		formatNearDay,
		formatWeekday
	} from '#lib/dates.js';
	import { moods } from '#lib/moods.js';
	import { m } from '#lib/paraglide/messages.js';
	import { doneTasks, planDay } from '#lib/tasks/day.js';
	import { finishedOn } from '#lib/tasks/finished.js';
	import Loadable from './Loadable.svelte';
	import LogForm from './LogForm.svelte';
	import PageHeader from './ui/PageHeader.svelte';
	import Stamp from './ui/Stamp.svelte';
	import Tabs from './ui/Tabs.svelte';

	let { date, timeZone, userId }: { date: string; timeZone: string; userId: string } = $props();

	const wide = new MediaQuery('min-width: 48rem');
	const day = useResource(async (signal) => {
		const [log, tasks, history, today] = await Promise.all([
			getDailyLog(date, { signal }),
			getTaskDay(date, { signal }),
			listDailyLogs({ from: addDays(date, -30), to: addDays(date, -1) }, { signal }),
			getTodayLog({ signal })
		]);
		const { focus } = planDay(tasks);
		// An occurrence can be ticked days later. The time would say nothing then.
		const times = finishedOn(tasks, timeZone)
			.filter(({ at }) => currentDay(timeZone, at) === date)
			.map(({ task, at }) => [task.id, formatClock(at, timeZone)] as const);
		return {
			log,
			done: doneTasks(tasks),
			times: new Map(times),
			stamped: focus.length > 0 && focus.every(({ status }) => status === 'done'),
			history: history.dailyLogs.toReversed(),
			today: today.date
		};
	});
	const isPast = $derived(day.data !== undefined && date < day.data.today);
</script>

{#snippet tabs()}
	<Tabs
		items={[
			{ value: 'today', label: m.nav_today() },
			{ value: 'log', label: m.nav_log() }
		]}
		value="log"
		label={m.log_when()}
		onchange={() => void goto(resolve('/(app)'))}
	/>
{/snippet}
{#snippet actions()}
	<nav aria-label={m.nav_log()} class="flex flex-wrap items-center gap-2">
		<a
			class="icon-button"
			aria-label={m.log_previous()}
			href={resolve('/(app)/log/[date]', { date: addDays(date, -1) })}
		>
			<CaretLeftIcon weight="bold" size="1.25rem" aria-hidden="true" />
		</a>
		{#if isPast && day.data}
			<a
				class="icon-button"
				aria-label={m.log_next()}
				href={resolve('/(app)/log/[date]', { date: addDays(date, 1) })}
			>
				<CaretRightIcon weight="bold" size="1.25rem" aria-hidden="true" />
			</a>
			<a class="button" href={resolve('/(app)/log/[date]', { date: day.data.today })}>
				{m.log_today()}
			</a>
		{/if}
	</nav>
{/snippet}

<PageHeader
	title={m.log_title({ day: formatWeekday(date) })}
	detail={formatDate(date)}
	tabs={wide.current ? tabs : undefined}
	{actions}
/>

<Loadable resource={day}>
	{#snippet children({ log, done, times, stamped, history, today }: Loaded<typeof day>)}
		<div class="grid gap-2.5 md:gap-3.5 lg:grid-cols-3 lg:items-start">
			<div class="min-w-0 lg:col-span-2"><LogForm {log} {userId} /></div>
			<div class="grid min-w-0 gap-2.5 md:gap-3.5">
				<section class="card">
					<div class="flex items-start justify-between gap-3">
						<h2 class="text-heading">{m.log_done()}</h2>
						{#if stamped}<span class="-mt-1 w-20 shrink-0"><Stamp {date} /></span>{/if}
					</div>
					<ul class="mt-1">
						{#each done as task (task.id)}
							<li class="flex items-baseline gap-3">
								<a
									class="min-w-0 flex-1 py-2.5 font-medium wrap-anywhere underline-offset-4 hover:underline"
									href={resolve('/(app)/tasks/[id]', { id: task.id })}
								>
									{task.title}
								</a>
								{#if times.has(task.id)}
									<span class="shrink-0 text-caption text-muted-foreground tabular-nums">
										{m.log_done_at({ time: times.get(task.id) ?? '' })}
									</span>
								{/if}
							</li>
						{:else}
							<li class="py-2 text-muted-foreground">{m.log_done_empty()}</li>
						{/each}
					</ul>
				</section>

				<section class="card">
					<h2 class="text-heading">{m.log_history()}</h2>
					<ul class="mt-1">
						{#each history as entry (entry.date)}
							{const mood = $derived(moods.find(({ value }) => value === entry.mood))}
							<li class="border-b border-hairline last:border-b-0">
								<a
									class="group block py-3"
									href={resolve('/(app)/log/[date]', { date: entry.date })}
								>
									<span class="flex items-baseline justify-between gap-3">
										<span class="font-semibold underline-offset-4 group-hover:underline">
											{formatNearDay(entry.date, today)}
										</span>
										{#if mood}
											<span class="shrink-0 text-caption">{mood.label()}</span>
										{/if}
									</span>
									{#if entry.note}
										<span class="line-clamp-2 text-caption wrap-anywhere text-muted-foreground">
											{entry.note}
										</span>
									{/if}
								</a>
							</li>
						{:else}
							<li class="py-2 text-muted-foreground">{m.log_history_empty()}</li>
						{/each}
					</ul>
				</section>
			</div>
		</div>
	{/snippet}
</Loadable>
