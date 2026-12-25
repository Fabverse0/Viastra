<script lang="ts">
	import { resolve } from '$app/paths';
	import { getDailyLog, getTodayLog, listDailyLogs } from '#lib/api/dailylog.js';
	import { getTaskDay } from '#lib/api/tasks.js';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { addDays, formatDay } from '#lib/dates.js';
	import { moods } from '#lib/moods.js';
	import { m } from '#lib/paraglide/messages.js';
	import { planDay } from '#lib/tasks/day.js';
	import Loadable from './Loadable.svelte';
	import LogForm from './LogForm.svelte';

	let { date }: { date: string } = $props();

	const day = useResource(async (signal) => {
		const [log, tasks, history, today] = await Promise.all([
			getDailyLog(date, { signal }),
			getTaskDay(date, { signal }),
			listDailyLogs({ from: addDays(date, -30), to: addDays(date, -1) }, { signal }),
			getTodayLog({ signal })
		]);
		const { focus, closed } = planDay(tasks);
		return {
			log,
			done: [...focus, ...closed].filter(({ status }) => status === 'done'),
			history: history.dailyLogs.toReversed(),
			today: today.date
		};
	});
	const moodOf = (value: number | null) => moods.find((mood) => mood.value === value);
</script>

<Loadable resource={day}>
	{#snippet children({ log, done, history, today }: Loaded<typeof day>)}
		<nav aria-label={m.nav_log()} class="mt-4 flex flex-wrap gap-2">
			<a class="button" href={resolve('/(app)/log/[date]', { date: addDays(date, -1) })}>
				{m.log_previous()}
			</a>
			{#if date < today}
				<a class="button" href={resolve('/(app)/log/[date]', { date: addDays(date, 1) })}>
					{m.log_next()}
				</a>
				<a class="button" href={resolve('/(app)/log/[date]', { date: today })}>{m.log_today()}</a>
			{/if}
		</nav>

		<LogForm {log} />

		<section class="mt-8">
			<h2 class="text-lg font-semibold">{m.log_done()}</h2>
			<ul class="mt-2 list-disc pl-5">
				{#each done as { task } (task.id)}
					<li class="py-1">
						<a
							class="wrap-anywhere underline-offset-4 hover:underline"
							href={resolve('/(app)/tasks/[id]', { id: task.id })}
						>
							{task.title}
						</a>
					</li>
				{:else}
					<li class="-ml-5 list-none text-muted-foreground">{m.log_done_empty()}</li>
				{/each}
			</ul>
		</section>

		<section class="mt-8">
			<h2 class="text-lg font-semibold">{m.log_history()}</h2>
			<ul class="mt-2">
				{#each history as entry (entry.date)}
					{const mood = $derived(moodOf(entry.mood))}
					<li class="border-b">
						<a
							class="block py-3 hover:bg-muted"
							href={resolve('/(app)/log/[date]', { date: entry.date })}
						>
							<span class="underline underline-offset-4">{formatDay(entry.date)}</span>
							{#if mood}
								<span class="ml-2">
									<span aria-hidden="true">{mood.emoji}</span>
									{mood.label()}
								</span>
							{/if}
							{#if entry.note}
								<span class="line-clamp-2 text-sm wrap-anywhere text-muted-foreground">
									{entry.note}
								</span>
							{/if}
						</a>
					</li>
				{:else}
					<li class="text-muted-foreground">{m.log_history_empty()}</li>
				{/each}
			</ul>
		</section>
	{/snippet}
</Loadable>
