<script lang="ts">
	import { resolve } from '$app/paths';
	import { listDailyLogs, patchDailyLog, type Mood } from '#lib/api/dailylog.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import MoodPicker from '#lib/components/MoodPicker.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action, useResource } from '#lib/data/resource.svelte.js';
	import { addDays } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';

	let { date }: { date: string } = $props();

	const yesterday = $derived(addDays(date, -1));
	const logs = useResource(
		async (signal) =>
			(await listDailyLogs({ from: addDays(date, -1), to: date }, { signal })).dailyLogs
	);
	const action = new Action();
	let which = $state<'yesterday' | 'today'>('today');

	const shown = $derived(which === 'today' ? date : yesterday);
	const log = $derived(logs.data?.find((one) => one.date === shown));
	const text = $derived(log?.note.trim() || log?.gratitude.trim());

	function save(mood: Mood | null) {
		const day = shown;
		void action.run(async () => {
			const saved = await patchDailyLog(day, { mood });
			logs.data = [...(logs.data ?? []).filter((one) => one.date !== day), saved];
		});
	}
</script>

<section class="card flex flex-col">
	<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
		<h2 class="text-heading">{m.nav_log()}</h2>
		<Tabs
			items={[
				{ value: 'yesterday', label: m.today_yesterday() },
				{ value: 'today', label: m.nav_today() }
			]}
			value={which}
			label={m.today_log_day()}
			size="small"
			onchange={(day: typeof which) => (which = day)}
		/>
	</div>
	<ErrorNote error={logs.error} stale={logs.data !== undefined} onretry={logs.reload} />
	<p class="mt-2 mb-3 line-clamp-2 min-h-5 text-caption wrap-anywhere text-muted-foreground">
		{#if logs.data}
			{text || (which === 'today' ? m.today_log_none() : m.today_log_none_yesterday())}
		{/if}
	</p>
	<MoodPicker
		value={log?.mood ?? null}
		label={m.today_mood()}
		disabled={action.pending}
		onchoose={save}
	/>
	<ErrorNote error={action.error} />
	<div class="mt-auto pt-3">
		<a class="button w-full" href={resolve('/(app)/log/[date]', { date: shown })}>
			{text ? m.today_log_continue() : m.today_log_open()}
		</a>
	</div>
</section>
