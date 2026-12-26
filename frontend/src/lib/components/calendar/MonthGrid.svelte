<script lang="ts">
	import Stamp from '#lib/components/ui/Stamp.svelte';
	import { getBoard } from '#lib/calendar/board.js';
	import { countText } from '#lib/calendar/describe.js';
	import { dayEntries, type Entry } from '#lib/calendar/entries.js';
	import { monthDays, monthOf } from '#lib/calendar/range.js';
	import { formatNearDay, weekdayOf } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import Chip from './Chip.svelte';
	import WeekdayNames from './WeekdayNames.svelte';

	let {
		date,
		entries,
		stamps,
		onselect
	}: {
		/** The chosen day. */
		date: string;
		entries: Entry[];
		/** Days on which every focus was done. */
		stamps: string[];
		onselect: (day: string) => void;
	} = $props();

	const board = getBoard();
	const MOST = 3;
	const days = $derived(
		monthDays(date).map((day) => {
			const all = dayEntries(entries, day);
			return { day, all, shown: all.length > MOST + 1 ? all.slice(0, MOST) : all };
		})
	);
</script>

<WeekdayNames />
<div class="grid-month">
	{#each days as { day, all, shown } (day)}
		<div
			class={[
				'day',
				{
					outside: monthOf(day) !== monthOf(date),
					sunday: weekdayOf(day) === 6,
					today: day === board.today,
					chosen: day === date,
					target: board.drag.at(day, 'month')
				}
			]}
			data-month={day}
		>
			<button
				type="button"
				class={['number', { stamped: stamps.includes(day) }]}
				aria-pressed={day === date}
				aria-current={day === board.today ? 'date' : undefined}
				onclick={() => onselect(day)}
			>
				{#if stamps.includes(day)}
					<Stamp date={day} small />
				{:else}
					<span aria-hidden="true">{Number(day.slice(8))}</span>
				{/if}
				<span class="sr-only">{formatNearDay(day, board.today)}, {countText(all.length)}</span>
			</button>
			<ul>
				{#each shown as entry (entry.key)}<Chip {entry} {day} />{/each}
			</ul>
			{#if all.length > shown.length}
				<button type="button" class="more" onclick={() => onselect(day)}>
					{m.calendar_more({ count: all.length - shown.length })}
					<span class="sr-only">, {formatNearDay(day, board.today)}</span>
				</button>
			{/if}
		</div>
	{/each}
</div>

<style>
	.grid-month {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		border-top: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
		border-left: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
	}
	.day {
		position: relative;
		min-height: 9.25rem;
		padding: 0.3125rem;
		border-right: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
		border-bottom: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
	}
	.day.today {
		background: color-mix(in srgb, var(--color-raise) 59%, transparent);
	}
	.day.chosen {
		border-radius: 0.75rem;
		box-shadow: inset 0 0 0 2px var(--color-ink);
	}
	.day.target {
		background: color-mix(in srgb, var(--color-ink) 8%, transparent);
	}
	.number {
		display: grid;
		place-items: center;
		width: 2.125rem;
		height: 2.125rem;
		margin-bottom: 0.1875rem;
		border-radius: 50%;
		font-weight: 650;
		font-variant-numeric: tabular-nums;
	}
	/* The empty part of a day chooses it as well. */
	.number::before {
		content: '';
		position: absolute;
		inset: 0;
	}
	.number:focus-visible {
		outline-offset: 0;
	}
	.sunday .number {
		color: var(--color-holiday);
	}
	.outside .number {
		color: var(--color-ink-faint);
	}
	.today .number {
		background: var(--color-signal);
		color: var(--color-on-ink);
	}
	.number.stamped {
		background: none;
		color: inherit;
	}
	.today .number.stamped {
		color: var(--color-signal);
	}
	ul {
		position: relative;
		display: grid;
		gap: 0.1875rem;
		pointer-events: none;
	}
	ul > :global(*) {
		pointer-events: auto;
	}
	.more {
		position: relative;
		min-height: 1.5rem;
		padding-inline: 0.4375rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	@media (hover: hover) and (pointer: fine) {
		.day:not(.today) .number:hover {
			background: color-mix(in srgb, var(--color-ink) 8%, transparent);
		}
		.more:hover {
			text-decoration: underline;
		}
	}
</style>
