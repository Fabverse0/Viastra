<script lang="ts">
	import { tick } from 'svelte';
	import { getCalendar } from '#lib/api/calendar.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import { agendaRange, joinCalendars, windows } from '#lib/calendar/agenda.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { dayTitle } from '#lib/calendar/describe.js';
	import { collectEntries, dayEntries, isShown } from '#lib/calendar/entries.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import {
		LAST_DAY,
		addDays,
		daysBetween,
		formatDate,
		formatDayOfYear,
		formatNearDay,
		formatWeekday,
		weekdayOf
	} from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryList from './EntryList.svelte';

	let { date, hidden }: { date: string; hidden: readonly string[] } = $props();

	const board = getBoard();
	let earlier = $state(0);
	let later = $state(1);
	let adding = $state(false);
	let list = $state<HTMLElement>();

	const resource = useResource(async (signal) => {
		const parts = windows(agendaRange(date, earlier, later));
		return joinCalendars(await Promise.all(parts.map((part) => getCalendar(part, { signal }))));
	});
	const days = $derived.by(() => {
		const { data } = resource;
		if (!data) return [];
		const entries = collectEntries(data).filter((entry) => isShown(entry, hidden));
		return Array.from({ length: daysBetween(data.from, data.to) + 1 }, (_, index) => {
			const day = addDays(data.from, index);
			return { day, list: dayEntries(entries, day) };
		}).filter(({ list }) => list.length > 0);
	});

	const busy = $derived(adding || resource.loading);

	async function more(direction: 'earlier' | 'later') {
		if (busy) return;
		adding = true;
		const before = new Set(days.map(({ day }) => day));
		const [top, height] = [scrollY, document.documentElement.scrollHeight];
		if (direction === 'earlier') earlier++;
		else later++;
		await tick();
		await resource.settled();
		adding = false;
		if (resource.error !== undefined) {
			// The button tries the same days again.
			if (direction === 'earlier') earlier--;
			else later--;
			return;
		}
		await tick();
		const added = days.filter(({ day }) => !before.has(day));
		const next = direction === 'earlier' ? added.at(-1) : added[0];
		// What was on screen stays there while days are added above it.
		if (direction === 'earlier') {
			scrollTo({ top: top + document.documentElement.scrollHeight - height });
		}
		const heading = next && list?.querySelector<HTMLElement>(`[data-day="${next.day}"] h2`);
		if (!heading) return;
		heading.tabIndex = -1;
		heading.focus({ preventScroll: direction === 'earlier' });
	}
</script>

<ErrorNote error={resource.error} stale={resource.data !== undefined} onretry={resource.reload} />
{#if resource.data}
	{const { from, to } = $derived(resource.data)}
	{#if from > '2000-01-01'}
		<button type="button" class="button" aria-disabled={busy} onclick={() => more('earlier')}>
			{m.calendar_agenda_earlier()}
		</button>
	{/if}
	<div class="agenda" bind:this={list} aria-busy={resource.loading}>
		{#each days as { day, list } (day)}
			<section data-day={day}>
				<h2 class={{ sunday: weekdayOf(day) === 6, today: day === board.today }}>
					<b aria-hidden="true">{Number(day.slice(8))}</b>
					<span class="name">
						{day <= addDays(board.today, 1) && day >= board.today
							? dayTitle(day, board.today)
							: formatWeekday(day)}
					</span>
					<small>
						{Math.abs(daysBetween(board.today, day)) > 300 ? formatDate(day) : formatDayOfYear(day)}
					</small>
				</h2>
				<EntryList entries={list} {day} />
			</section>
		{:else}
			<p class="py-4 text-ink-soft">
				{m.calendar_agenda_empty({
					from: formatNearDay(from, board.today),
					to: formatNearDay(to, board.today)
				})}
			</p>
		{/each}
	</div>
	{#if to < LAST_DAY}
		<div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2">
			<button type="button" class="button" aria-disabled={busy} onclick={() => more('later')}>
				{m.calendar_agenda_later()}
			</button>
			<p class="text-caption text-ink-soft" role="status">
				{m.calendar_agenda_until({ date: formatNearDay(to, board.today) })}
			</p>
		</div>
	{/if}
{:else if resource.error === undefined}
	<p role="status" class="py-4 text-ink-soft">{m.loading()}</p>
{/if}

<style>
	.agenda {
		margin-block: 1rem;
	}
	section {
		padding-block: 0.875rem 0.5rem;
		border-top: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
	}
	section:first-child {
		border-top: 0;
	}
	h2 {
		display: flex;
		align-items: baseline;
		flex-wrap: wrap;
		column-gap: 0.5rem;
		margin-bottom: 0.5rem;
		font-size: 1.125rem;
		font-weight: 700;
		line-height: 1.3;
	}
	h2:focus {
		outline: none;
	}
	b {
		display: none;
	}
	small {
		color: var(--color-ink-soft);
		font-size: 0.875rem;
		font-weight: 500;
	}
	.sunday {
		color: var(--color-holiday);
	}
	.today :is(b, .name) {
		color: var(--color-signal);
	}
	@media (width >= 48rem) {
		section {
			display: grid;
			grid-template-columns: 10.5rem minmax(0, 1fr);
		}
		h2 {
			display: grid;
			grid-template-columns: 3.25rem minmax(0, 1fr);
			align-content: start;
			align-items: start;
			margin: 0;
			padding-top: 0.4375rem;
			font-size: 1rem;
		}
		b {
			display: block;
			grid-row: 1 / 3;
			font-size: 2.25rem;
			font-weight: 720;
			line-height: 2.625rem;
			letter-spacing: -0.04em;
			font-variant-numeric: tabular-nums;
		}
	}
</style>
