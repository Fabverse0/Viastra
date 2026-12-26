<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import { getCalendar } from '#lib/api/calendar.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { now } from '#lib/data/clock.svelte.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { calendarHref } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	import { agendaOf, fitting, type AgendaEntry } from '#lib/today/agenda.js';

	let { date, areas }: { date: string; areas: Area[] } = $props();

	const LIMIT = 4;

	const calendar = useResource((signal) => getCalendar({ from: date, to: date }, { signal }));
	const entries = $derived(calendar.data && agendaOf(calendar.data, date));
	const shown = $derived(entries && fitting(entries, LIMIT, now()));
	const hidden = $derived(entries && shown ? entries.length - shown.length : 0);

	const hrefOf = ({ type, id }: AgendaEntry) =>
		type === 'task' ? resolve('/(app)/tasks/[id]', { id }) : calendarHref({ event: id });
</script>

<section class="card flex flex-col">
	<h2 class="text-heading">{m.today_calendar_title()}</h2>
	<ErrorNote error={calendar.error} stale={calendar.data !== undefined} onretry={calendar.reload} />
	{#if shown}
		<ul class="mt-1">
			{#each shown as entry (entry.key)}
				{const area = $derived(areas.find(({ id }) => id === entry.areaId))}
				<li class="entry">
					<span class="pt-0.5 text-caption text-muted-foreground tabular-nums">{entry.start}</span>
					<AreaIcon {area} />
					<div class="min-w-0">
						<!-- The addresses are resolved in hrefOf. -->
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
						<a href={hrefOf(entry)} class={['title line-clamp-3', entry.done && 'done']}>
							{entry.title}
						</a>
						<p class="flex flex-wrap gap-x-2 text-caption text-muted-foreground tabular-nums">
							{#each entry.details as detail, index (index)}
								<span class="wrap-anywhere">{detail}</span>
							{/each}
							{#if entry.done}<span>{m.today_calendar_done()}</span>{/if}
							{#if area}<span class="sr-only">{area.name}</span>{/if}
						</p>
					</div>
				</li>
			{:else}
				<li class="py-2 text-muted-foreground">{m.today_calendar_empty()}</li>
			{/each}
		</ul>
		<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
		<a class="button-quiet mt-auto -ml-3 self-start" href={calendarHref({ view: 'day', date })}>
			{hidden > 0 ? m.today_calendar_more({ count: hidden }) : m.today_calendar_open()}
		</a>
	{:else if calendar.error === undefined}
		<!-- About as high as an empty day, so that little moves when it arrives. -->
		<p role="status" class="min-h-24 pt-3 text-muted-foreground">{m.loading()}</p>
	{/if}
</section>

<style>
	.entry {
		position: relative;
		display: grid;
		grid-template-columns: 4.25rem 1.25rem minmax(0, 1fr);
		align-items: start;
		column-gap: 0.5rem;
		min-height: 2.75rem;
		padding-block: 0.375rem;
	}
	.title {
		font-weight: 600;
		line-height: 1.3;
		overflow-wrap: anywhere;
		text-underline-offset: 4px;
	}
	/* The whole row can be touched. */
	.title::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	.done {
		color: var(--muted-foreground);
		text-decoration-line: line-through;
	}
	@media (hover: hover) and (pointer: fine) {
		.title:hover {
			text-decoration-line: underline;
		}
		.done:hover {
			text-decoration-line: underline line-through;
		}
	}
</style>
