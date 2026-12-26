<script lang="ts">
	import { getBoard } from '#lib/calendar/board.js';
	import { weekDays } from '#lib/calendar/range.js';
	import { formatNearDay, formatWeekday, weekdayOf } from '#lib/dates.js';

	let { date, onselect }: { date: string; onselect: (day: string) => void } = $props();
	const board = getBoard();
</script>

<div class="strip">
	{#each weekDays(date) as day (day)}
		<button
			type="button"
			class={{ sunday: weekdayOf(day) === 6, today: day === board.today }}
			aria-pressed={day === date}
			aria-current={day === board.today ? 'date' : undefined}
			aria-label={formatNearDay(day, board.today)}
			onclick={() => onselect(day)}
		>
			{formatWeekday(day).slice(0, 3)}
			<b>{Number(day.slice(8))}</b>
		</button>
	{/each}
</div>

<style>
	/* Stays at the top while the hours scroll below it. */
	.strip {
		position: sticky;
		z-index: 6;
		top: 0;
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		margin-inline: -1rem;
		padding: calc(0.375rem + env(safe-area-inset-top)) 0.625rem 0.375rem;
		background: var(--color-strip);
	}
	button {
		display: grid;
		align-content: center;
		justify-items: center;
		gap: 0.125rem;
		min-width: 0;
		height: 4rem;
		border-radius: 1.375rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	b {
		color: var(--color-ink);
		font-size: 1.1875rem;
		font-weight: 700;
		line-height: 1.2;
		font-variant-numeric: tabular-nums;
	}
	.sunday,
	.sunday b {
		color: var(--color-holiday);
	}
	.today,
	.today b {
		color: var(--color-signal);
	}
	button:active {
		background: color-mix(in srgb, var(--color-raise) 44%, transparent);
	}
	button[aria-pressed='true'] {
		background: var(--color-ink);
	}
	button[aria-pressed='true'],
	button[aria-pressed='true'] b {
		color: var(--color-on-ink);
	}
</style>
