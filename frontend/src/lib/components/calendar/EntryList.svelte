<script lang="ts">
	import FlagIcon from 'phosphor-svelte/lib/FlagIcon';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import Tick from '#lib/components/ui/Tick.svelte';
	import { getBoard } from '#lib/calendar/board.js';
	import { describeEntry, entryLabel } from '#lib/calendar/describe.js';
	import { isGoal, type Entry } from '#lib/calendar/entries.js';
	import { clockAt, showTime } from '#lib/calendar/hours.js';
	import { m } from '#lib/paraglide/messages.js';
	import Check from './Check.svelte';

	let {
		entries,
		day,
		small = false
	}: {
		entries: Entry[];
		day: string;
		/** Without a card around each row, for the narrow list beside the month. */
		small?: boolean;
	} = $props();

	const board = getBoard();
	const startOf = ({ hours, firstDay }: Entry) =>
		hours && firstDay === day ? showTime(clockAt(hours.start)) : '';
</script>

<ul class={{ small }}>
	{#each entries as entry (entry.key)}
		{const area = $derived(board.areaOf(entry))}
		{const done = $derived(board.ticks.isDone(entry))}
		{const skipped = $derived(entry.kind === 'task' && entry.item.status === 'skipped')}
		{const words = $derived(describeEntry(entry, day))}
		<li>
			<span class="time" aria-hidden="true">{startOf(entry)}</span>
			<div class={['row', { goal: isGoal(entry), done: done || skipped }]}>
				{#if isGoal(entry)}
					<FlagIcon weight="fill" size="1.25rem" class="shrink-0" aria-hidden="true" />
				{:else}
					<AreaIcon {area} />
				{/if}
				<button
					type="button"
					class="name"
					aria-label={entryLabel(entry, day, area?.name, done)}
					onclick={() => board.open(entry, day)}
				>
					<span class="title">{entry.title}</span>
					{#if words.length > 0}
						<span class="words">
							{#each words as word, index (index)}<span>{word}</span>{/each}
						</span>
					{/if}
				</button>
				{#if board.ticks.canTick(entry, board.today)}
					{const task = $derived(entry)}
					{const label = $derived(`${m.calendar_mark_done()}: ${entry.title}`)}
					{const save = (next: boolean) => board.ticks.set(task, next)}
					{#if small}
						<Check checked={done} {label} color={area?.color} size="list" onchange={save} />
					{:else}
						<Tick checked={done} {label} color={area?.color} onchange={save} />
					{/if}
				{/if}
			</div>
		</li>
	{/each}
</ul>

<style>
	li {
		display: grid;
		grid-template-columns: 2.875rem minmax(0, 1fr);
		gap: 0.375rem;
		margin-bottom: 0.375rem;
	}
	.time {
		padding-top: 1.0625rem;
		color: var(--color-ink-soft);
		font-size: 0.875rem;
		font-variant-numeric: tabular-nums;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.6875rem;
		min-width: 0;
		min-height: 3.5rem;
		padding-left: 1rem;
		padding-right: 0.25rem;
		border-radius: 1.1875rem;
		background: var(--color-button);
		box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-ink) 8%, transparent);
	}
	.row.goal {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	.name {
		flex: 1;
		min-width: 0;
		padding-block: 0.5625rem;
		border-radius: var(--radius-chip);
		text-align: left;
	}
	.title {
		display: block;
		font-weight: 600;
		line-height: 1.3;
		overflow-wrap: anywhere;
		text-underline-offset: 3px;
	}
	.words {
		display: flex;
		flex-wrap: wrap;
		column-gap: 0.5rem;
		margin-top: 0.0625rem;
		color: var(--color-ink-soft);
		font-size: 0.875rem;
		font-weight: 500;
		line-height: 1.35;
		font-variant-numeric: tabular-nums;
	}
	.goal .words {
		color: var(--color-on-ink-soft);
	}
	.done .title {
		color: var(--color-ink-soft);
		text-decoration: line-through;
		text-decoration-thickness: 1.5px;
	}
	.small li {
		margin: 0;
	}
	.small .time {
		padding-top: 0.75rem;
	}
	.small .row {
		min-height: 2.75rem;
		padding-inline: 0;
		border-radius: var(--radius-chip);
		background: none;
		box-shadow: none;
	}
	.small .row.goal {
		margin-block: 0.125rem;
		padding-inline: 0.625rem;
		background: var(--color-ink);
	}
	.small .words {
		font-size: 0.8125rem;
	}
	@media (width < 22.5rem) {
		li {
			grid-template-columns: 2.5rem minmax(0, 1fr);
			gap: 0.25rem;
		}
		.row {
			gap: 0.5rem;
			padding-left: 0.75rem;
		}
	}
	@media (hover: hover) and (pointer: fine) {
		.name:hover .title {
			text-decoration-line: underline;
		}
		.done .name:hover .title {
			text-decoration-line: underline line-through;
		}
	}
</style>
