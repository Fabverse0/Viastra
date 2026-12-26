<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import Stamp from '#lib/components/ui/Stamp.svelte';
	import { areaTones } from '#lib/areas/look.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { countText } from '#lib/calendar/describe.js';
	import { dayEntries, isGoal, type Entry } from '#lib/calendar/entries.js';
	import { monthDays, monthOf, monthTitle, stepMonth } from '#lib/calendar/range.js';
	import { formatNearDay, weekdayOf } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import WeekdayNames from './WeekdayNames.svelte';

	let {
		date,
		entries,
		stamps,
		heading = false,
		onselect
	}: {
		date: string;
		entries: Entry[];
		stamps: string[];
		/** With the name of the month and its own arrows, beside another view. */
		heading?: boolean;
		onselect: (day: string) => void;
	} = $props();

	const board = getBoard();

	function dots(all: Entry[]): string[] {
		const colors = all.map((entry) =>
			isGoal(entry) ? 'var(--color-ink)' : areaTones[board.areaOf(entry)?.color ?? 'gray'].strong
		);
		return [...new Set(colors)].slice(0, 3);
	}
	const days = $derived(
		monthDays(date).map((day) => {
			const all = dayEntries(entries, day);
			return { day, count: all.length, dots: dots(all) };
		})
	);
</script>

{#if heading}
	<div class="mb-1.5 flex items-center gap-1.5">
		<h2 class="flex-1 text-heading">{monthTitle(date)}</h2>
		<button
			type="button"
			class="icon-button arrow"
			aria-label={m.calendar_previous_month()}
			onclick={() => onselect(stepMonth(date, -1))}
		>
			<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
		</button>
		<button
			type="button"
			class="icon-button arrow"
			aria-label={m.calendar_next_month()}
			onclick={() => onselect(stepMonth(date, 1))}
		>
			<CaretRightIcon weight="bold" size="1.125rem" aria-hidden="true" />
		</button>
	</div>
{/if}
<WeekdayNames center />
<div class="mini">
	{#each days as { day, count, dots } (day)}
		{const stamped = $derived(stamps.includes(day))}
		<button
			type="button"
			class={{
				outside: monthOf(day) !== monthOf(date),
				sunday: weekdayOf(day) === 6,
				today: day === board.today,
				stamped
			}}
			aria-pressed={day === date}
			aria-current={day === board.today ? 'date' : undefined}
			onclick={() => onselect(day)}
		>
			<span class="number" aria-hidden={!stamped}>
				{#if stamped}<Stamp date={day} small />{:else}{Number(day.slice(8))}{/if}
			</span>
			<span class="dots">
				{#each dots as color (color)}<i style:background={color}></i>{/each}
			</span>
			<span class="sr-only">{formatNearDay(day, board.today)}, {countText(count)}</span>
		</button>
	{/each}
</div>

<style>
	.arrow {
		width: 2.75rem;
		min-height: 2.75rem;
		background: var(--color-wash);
		box-shadow: none;
	}
	.mini {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
	}
	.mini button {
		position: relative;
		display: grid;
		justify-items: center;
		align-content: center;
		gap: 0.1875rem;
		min-width: 0;
		height: 3.25rem;
		border-radius: 0.875rem;
		font-size: 0.9375rem;
	}
	.number {
		display: grid;
		place-items: center;
		width: 2.125rem;
		height: 2.125rem;
		border-radius: 50%;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		transition: transform 120ms var(--ease-enter);
	}
	.mini button:active .number {
		transform: scale(0.94);
	}
	.mini button:focus-visible {
		outline-offset: -3px;
	}
	.sunday .number {
		color: var(--color-holiday);
	}
	.outside .number {
		color: var(--color-ink-faint);
		font-weight: 500;
	}
	[aria-pressed='true'] .number {
		background: color-mix(in srgb, var(--color-ink) 9%, transparent);
		box-shadow: inset 0 0 0 2px var(--color-ink);
	}
	.today .number {
		background: var(--color-signal);
		color: var(--color-on-ink);
		font-weight: 750;
	}
	.today[aria-pressed='true'] .number {
		box-shadow: 0 0 0 2.5px var(--color-ink);
	}
	.stamped .number {
		background: none;
		color: inherit;
	}
	.today.stamped .number {
		color: var(--color-signal);
	}
	.dots {
		display: flex;
		gap: 0.1875rem;
		height: 0.375rem;
	}
	.dots i {
		width: 0.375rem;
		height: 0.375rem;
		border-radius: 50%;
	}
	.outside .dots {
		visibility: hidden;
	}
	@media (hover: hover) and (pointer: fine) {
		.mini button:not(.today, .stamped, [aria-pressed='true']):hover .number {
			background: color-mix(in srgb, var(--color-ink) 5%, transparent);
		}
	}
</style>
