<script lang="ts">
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { areaTones } from '#lib/areas/look.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { entryLabel } from '#lib/calendar/describe.js';
	import type { Segment } from '#lib/calendar/entries.js';
	import { DAY, clockAt, showTime, type Placed } from '#lib/calendar/hours.js';
	import { resized } from '#lib/calendar/moves.js';
	import { daysBetween } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryMark from './EntryMark.svelte';

	let {
		segment,
		day,
		place,
		wide
	}: {
		segment: Segment;
		day: string;
		place: Placed;
		/** Whether the day has the whole width, so that the end time fits too. */
		wide: boolean;
	} = $props();

	const board = getBoard();
	const entry = $derived(segment.entry);
	const area = $derived(board.areaOf(entry));
	const done = $derived(board.ticks.isDone(entry));
	const skipped = $derived(entry.kind === 'task' && entry.item.status === 'skipped');
	const ticking = $derived(board.ticks.canTick(entry, board.today));
	const from = $derived(showTime(clockAt((entry.hours ?? segment).start)));
	const range = $derived(
		m.calendar_range({ from, to: showTime(clockAt((entry.hours ?? segment).end)) })
	);
	const length = $derived(segment.end - segment.start);
	/** The minutes of a longer whole that are on an earlier day. */
	const offset = $derived(
		segment.startsBefore && entry.hours
			? daysBetween(entry.firstDay, day) * DAY - entry.hours.start
			: 0
	);

	function stretch(minuteDay: string, minute: number) {
		const start = entry.hours?.start ?? 0;
		return { date: entry.firstDay, start, end: resized(entry, minuteDay, minute) };
	}
</script>

<li
	class={[
		'block-entry',
		{
			short: length <= 60,
			tiny: length < 45,
			wide,
			before: segment.startsBefore,
			after: segment.endsAfter,
			done: done || skipped,
			away: board.drag.active?.source.key === entry.key
		}
	]}
	data-block={length}
	style:--soft={areaTones[area?.color ?? 'gray'].soft}
	style:top="{(segment.start / DAY) * 100}%"
	style:height="{(length / DAY) * 100}%"
	style:left="{(place.column / place.columns) * 100}%"
	style:width="{100 / place.columns}%"
	{@attach board.drag.move(
		() => board.sourceOf(entry, offset),
		(slot) => board.drop(entry, slot)
	)}
>
	<div class="inside">
		{#if ticking || wide}<EntryMark {entry} />{/if}
		<button
			type="button"
			aria-label={entryLabel(entry, day, area?.name, done)}
			title={entry.title}
			onclick={() => board.open(entry, day)}
		>
			<b>{entry.title}</b>
			<span class="times">
				{#if ticking || !wide}<AreaIcon {area} size="0.8125rem" />{/if}
				<span class="range">{range}</span><span class="from">{from}</span>
			</span>
		</button>
	</div>
	{#if !segment.endsAfter && board.sourceOf(entry)}
		<span
			class="pull"
			{@attach board.drag.resize(
				() => ({ ...board.sourceOf(entry)!, slot: stretch }),
				(slot) => board.drop(entry, slot)
			)}
		></span>
	{/if}
</li>

<style>
	.block-entry {
		position: absolute;
		padding: 1px;
		container-type: inline-size;
	}
	.inside {
		position: relative;
		display: flex;
		align-items: flex-start;
		gap: 0.375rem;
		height: 100%;
		padding: 0.3125rem 0.25rem 0.1875rem 0.5rem;
		border-radius: var(--radius-block);
		background: var(--soft);
		overflow: hidden;
	}
	.inside > :global(:is(.check, svg)) {
		z-index: 1;
		margin-top: 0.125rem;
	}
	.before .inside {
		border-top-left-radius: 0;
		border-top-right-radius: 0;
	}
	.after .inside {
		border-bottom-right-radius: 0;
		border-bottom-left-radius: 0;
	}
	button {
		flex: 1;
		min-width: 0;
		text-align: left;
	}
	/* The whole block opens it, except for the box. */
	button::before {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-block);
	}
	button:focus-visible {
		outline: none;
	}
	button:focus-visible::before {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: -3px;
	}
	b {
		display: block;
		font-size: 0.875rem;
		font-weight: 650;
		line-height: 1.2;
		overflow-wrap: break-word;
	}
	.range {
		display: none;
	}
	.times {
		display: flex;
		align-items: center;
		gap: 0.25rem;
		margin-top: 0.125rem;
		color: var(--color-block-note);
		font-size: 0.8125rem;
		line-height: 1.25;
		white-space: nowrap;
		font-variant-numeric: tabular-nums;
	}
	.short .inside {
		padding-block: 0.1875rem 0;
	}
	.short b {
		line-height: 1.4;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.tiny .inside {
		align-items: center;
		padding-block: 0;
		border-radius: var(--radius-chip);
	}
	.tiny .inside > :global(:is(.check, svg)) {
		margin-top: 0;
	}
	.tiny:not(.wide) .times {
		display: none;
	}
	/* Narrow because of the screen or because others are beside it, so its own width decides. */
	@container (width >= 11rem) {
		.wide .inside {
			gap: 0.5625rem;
			padding: 0.5rem 0.75rem;
		}
		.wide b {
			font-size: 1rem;
		}
		.wide .times {
			font-size: 0.875rem;
		}
		.wide.short .inside {
			align-items: center;
			padding-block: 0;
		}
		.wide.short .inside > :global(:is(.check, svg)) {
			margin-top: 0;
		}
		.wide.short button {
			display: flex;
			align-items: center;
			gap: 0.75rem;
		}
		.wide.short b {
			flex: 1;
			min-width: 0;
		}
		.wide.short .times {
			margin-top: 0;
		}
		.wide .range {
			display: inline;
		}
		.wide .from {
			display: none;
		}
	}
	@container (width < 6.5rem) {
		.inside {
			flex-direction: column;
			gap: 0.0625rem;
			padding: 0.25rem 0.125rem 0.125rem 0.3125rem;
		}
		button {
			flex: none;
			width: 100%;
		}
		/* A long word ends in dots here. Broken into syllables it is harder to read. */
		b {
			font-size: 0.8125rem;
			overflow: hidden;
			overflow-wrap: normal;
			text-overflow: ellipsis;
		}
		.short .times {
			display: none;
		}
	}
	@container (width < 3.75rem) {
		.times {
			display: none;
		}
	}
	.done b {
		text-decoration: line-through;
		text-decoration-thickness: 1.5px;
	}
	.away {
		opacity: 0.4;
	}
	.pull {
		position: absolute;
		z-index: 2;
		inset: auto 0 0;
		height: 0.5rem;
		cursor: ns-resize;
	}
	@media (hover: none) {
		.pull {
			display: none;
		}
	}
	@media (hover: hover) and (pointer: fine) {
		.inside:hover {
			filter: brightness(0.96);
		}
		.pull:hover {
			background: linear-gradient(
					#0000 3px,
					color-mix(in srgb, var(--color-ink) 33%, transparent) 3px 5px,
					#0000 5px
				)
				center / 26px 8px no-repeat;
		}
	}
</style>
