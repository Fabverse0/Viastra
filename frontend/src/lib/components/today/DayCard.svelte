<script lang="ts">
	import { resolve } from '$app/paths';
	import type { User } from '#lib/api/auth.js';
	import type { AreaColor } from '#lib/api/areas.js';
	import type { Task, TaskDay } from '#lib/api/tasks.js';
	import Sky from '#lib/components/ui/Sky.svelte';
	import { now } from '#lib/data/clock.svelte.js';
	import { clockMinutes, formatClock } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { DayPlan } from '#lib/tasks/day.js';
	import { finishedOn } from '#lib/tasks/finished.js';
	import { skyPeriod } from '#lib/ui/sky.js';
	import DayLine from './DayLine.svelte';

	let {
		user,
		day,
		plan,
		colorOf
	}: { user: User; day: TaskDay; plan: DayPlan; colorOf: (task: Task) => AreaColor } = $props();

	const greetings = { morning: m.today_morning, day: m.today_day, night: m.today_night };

	const time = $derived(now());
	const period = $derived(skyPeriod(Math.floor(clockMinutes(time, user.timeZone) / 60)));
	const name = $derived(user.name.trim().split(/\s+/)[0]);
	const items = $derived(
		[...plan.focus, ...plan.overdue, ...plan.open, ...plan.closed].filter(
			({ status }) => status !== 'skipped'
		)
	);
	const done = $derived(items.filter(({ status }) => status === 'done').length);
	const next = $derived(items.find(({ status }) => status === 'open')?.task);
	const finished = $derived(finishedOn(day, user.timeZone));
	const last = $derived(finished.at(-1));

	const summary = $derived.by(() => {
		if (items.length === 0) return m.today_no_tasks();
		if (done < items.length) return m.today_progress({ done, total: items.length });
		return items.length === 1 ? m.today_one_done() : m.today_all_done({ total: items.length });
	});
</script>

<Sky {period}>
	<div class="flex h-full flex-col">
		<h2 class="text-greeting wrap-anywhere">{greetings[period]({ name })}</h2>
		<p class="mt-2 line-clamp-3 text-task text-ink-soft">
			<b class="font-bold text-ink">{summary}</b>
			{#if next && done < items.length}
				{m.today_next()}
				<a
					class="wrap-anywhere text-ink underline-offset-4 hover:underline"
					href={resolve('/(app)/tasks/[id]', { id: next.id })}
				>
					{next.title}
				</a>.
			{/if}
		</p>
		<div class="mt-auto pt-6">
			<DayLine {finished} {time} timeZone={user.timeZone} {colorOf} />
		</div>
		<!-- Always there, so that the card keeps its height when the first task is done. -->
		<p class="mt-2 line-clamp-2 min-h-5 text-caption text-ink-soft">
			{#if last}
				<b class="font-bold wrap-anywhere text-ink">{last.task.title}</b>,
				{m.today_finished_at({ time: formatClock(last.at, user.timeZone) })}
			{/if}
		</p>
	</div>
</Sky>
