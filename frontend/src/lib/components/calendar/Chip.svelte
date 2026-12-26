<script lang="ts">
	import { areaTones } from '#lib/areas/look.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { entryLabel } from '#lib/calendar/describe.js';
	import { isGoal, type Entry } from '#lib/calendar/entries.js';
	import { addDays, daysBetween } from '#lib/dates.js';
	import EntryMark from './EntryMark.svelte';

	let { entry, day }: { entry: Entry; day: string } = $props();
	const board = getBoard();
	const area = $derived(board.areaOf(entry));
	const done = $derived(board.ticks.isDone(entry));
	const skipped = $derived(entry.kind === 'task' && entry.item.status === 'skipped');
</script>

<li
	class={[
		'chip-entry',
		{ goal: isGoal(entry), done, skipped, away: board.drag.active?.source.key === entry.key }
	]}
	style:--soft={areaTones[area?.color ?? 'gray'].soft}
	{@attach board.drag.move(
		() => board.sourceOf(entry),
		(slot) =>
			board.drop(
				entry,
				// A later day of something longer was grabbed, so its first day comes earlier.
				typeof slot.start === 'number'
					? slot
					: { ...slot, date: addDays(slot.date, daysBetween(day, entry.firstDay)) }
			)
	)}
>
	<EntryMark {entry} />
	<button
		type="button"
		aria-label={entryLabel(entry, day, area?.name, done)}
		title={entry.title}
		onclick={() => board.open(entry, day)}
	>
		<span>{entry.title}</span>
	</button>
</li>

<style>
	.chip-entry {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.375rem;
		min-width: 0;
		height: 1.625rem;
		padding-left: 0.4375rem;
		border-radius: var(--radius-chip);
		background: var(--soft);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	.goal {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	button {
		flex: 1;
		min-width: 0;
		height: 100%;
		padding-right: 0.4375rem;
		border-radius: var(--radius-chip);
		text-align: left;
	}
	/* The whole chip opens it, except for the box. */
	button::before {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	button:focus-visible {
		outline: none;
	}
	button:focus-visible::before {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: 1px;
	}
	.chip-entry > :global(.check) {
		z-index: 1;
	}
	button span {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.done span,
	.skipped span {
		text-decoration: line-through;
		text-decoration-thickness: 1.5px;
	}
	.away {
		opacity: 0.4;
	}
	@media (hover: hover) and (pointer: fine) {
		.chip-entry:hover {
			filter: brightness(0.96);
		}
		.goal:hover {
			background: var(--color-ink-hover);
			filter: none;
		}
	}
</style>
