<script lang="ts">
	import { listTimeline } from '#lib/api/timeline.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import { collectPages } from '#lib/data/pages.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { addDays, formatWeekday } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { countWeek } from '#lib/tasks/finished.js';

	let { date }: { date: string } = $props();

	// The timeline also holds moods and notes, so a busy week can need a second page.
	const week = useResource((signal) =>
		collectPages(
			2,
			(cursor) =>
				listTimeline({ from: addDays(date, -6), to: date, limit: 100, cursor }, { signal }),
			(page) => page.items
		)
	);
	const days = $derived(week.data && countWeek(week.data.items, date));
	const most = $derived(Math.max(1, ...(days ?? []).map(({ count }) => count)));
</script>

<!-- With even more events the first days would be too low. No number is better than a wrong one. -->
{#if !week.data?.hasMore}
	<section class="card">
		<h2 class="text-heading">{m.today_week_title()}</h2>
		<ErrorNote error={week.error} stale={week.data !== undefined} onretry={week.reload} />
		{#if days?.every(({ count }) => count === 0)}
			<p class="mt-2 text-muted-foreground">{m.today_week_empty()}</p>
		{:else}
			<ul class="mt-3 grid h-37 grid-cols-7 gap-1.5">
				{#each days ?? [] as { date: day, count } (day)}
					<li class="flex min-w-0 flex-col items-center justify-end gap-1.5">
						<span class="sr-only">{m.today_week_bar({ day: formatWeekday(day), count })}</span>
						<span aria-hidden="true" class="text-caption font-bold tabular-nums">{count}</span>
						<span
							aria-hidden="true"
							class={['w-full rounded-chip', day === date ? 'bg-ink' : 'bg-ink/25']}
							style:height="{Math.max(0.25, (count / most) * 5.25)}rem"
						></span>
						<span
							aria-hidden="true"
							class={[
								'w-full rounded-full py-1 text-center text-[0.8125rem] font-semibold',
								day === date ? 'bg-ink text-on-ink' : 'text-ink-soft'
							]}
						>
							{formatWeekday(day).slice(0, 3)}
						</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/if}
