<script lang="ts">
	import { untrack } from 'svelte';
	import { areaTones } from '#lib/areas/look.js';
	import { getBoard } from '#lib/calendar/board.js';
	import { dayEntries, hourSegments, type Entry } from '#lib/calendar/entries.js';
	import type { Span } from '#lib/calendar/event-form.js';
	import {
		DAY,
		clockAt,
		clockChange,
		minutesInto,
		openingMinute,
		placeBlocks,
		showTime
	} from '#lib/calendar/hours.js';
	import { now } from '#lib/data/clock.svelte.js';
	import { formatClock, formatNearDay, formatWeekday, weekdayOf } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import Chip from './Chip.svelte';
	import HourBlock from './HourBlock.svelte';

	let {
		days,
		entries,
		loaded,
		timeZone,
		scroll,
		todayJump,
		onopen,
		onnew
	}: {
		days: string[];
		entries: Entry[];
		/** The hours scroll to what matters once, when this is known. */
		loaded: boolean;
		timeZone: string;
		/** On a phone one day scrolls with the page. Otherwise it scrolls in its own box. */
		scroll: 'box' | 'page';
		todayJump: number;
		/** Opens one day of a week. */
		onopen: (day: string) => void;
		/** A place on empty hours was chosen. */
		onnew: (span: Span) => void;
	} = $props();

	const board = getBoard();
	const wide = $derived(days.length === 1);
	const clock = $derived(formatClock(now(), timeZone));
	const minute = $derived(minutesInto(clock.replace('.', ':')));
	const showsToday = $derived(days.includes(board.today));
	const columns = $derived(
		days.map((day) => {
			const segments = hourSegments(entries, day);
			return {
				day,
				segments,
				places: placeBlocks(segments),
				whole: dayEntries(entries, day).filter(({ hours }) => hours === null),
				change: clockChange(day, timeZone)
			};
		})
	);
	const changes = $derived(columns.flatMap(({ change }) => change ?? []));

	let box = $state<HTMLElement>();
	let head = $state<HTMLElement>();
	let body = $state<HTMLElement>();
	let opened = false;

	$effect(() => {
		if (!loaded || opened || !box || !body) return;
		opened = true;
		untrack(() => open(box as HTMLElement, body as HTMLElement));
	});

	let lastJump = 0;
	$effect(() => {
		if (!loaded || !todayJump || lastJump === todayJump || !box || !body) return;
		lastJump = todayJump;
		const [container, grid] = [box, body];
		untrack(() => scrollToToday(container, grid));
	});

	function scrollToToday(box: HTMLElement, body: HTMLElement) {
		const column = body.querySelector<HTMLElement>('.column')?.offsetWidth ?? 0;
		box.scrollLeft = Math.max(0, days.indexOf(board.today) - 1) * column;
	}

	function open(box: HTMLElement, body: HTMLElement) {
		const starts = columns.flatMap(({ segments }) => segments.map(({ start }) => start));
		const perMinute = body.offsetHeight / DAY;
		const now = showsToday ? minute : undefined;
		if (scroll === 'box') {
			const visible = (box.clientHeight - (head?.offsetHeight ?? 0)) / perMinute;
			box.scrollTop = openingMinute({ starts, now, visible }) * perMinute;
			// A phone shows three days of a week at once. The day before today stays in sight too.
			scrollToToday(box, body);
			return;
		}
		const BAR = 100;
		const STRIP = 90;
		const visible = (innerHeight - BAR - STRIP) / perMinute;
		const top = body.getBoundingClientRect().top;
		const wanted = now ?? Math.min(...starts, 300);
		// The start of the page says which day it is, so it only moves when it has to.
		if (top + (wanted + 60) * perMinute < innerHeight - BAR) return;
		scrollBy({ top: top + openingMinute({ starts, now, visible }) * perMinute - STRIP });
	}

	function choose(event: MouseEvent & { currentTarget: HTMLElement }, date: string) {
		if (event.target !== event.currentTarget) return;
		const { top, height } = event.currentTarget.getBoundingClientRect();
		const start = Math.floor((((event.clientY - top) / height) * DAY) / 30) * 30;
		onnew({ date, start, end: start + 60 });
	}

	const spot = (start: number, end: number) =>
		`top: ${(start / DAY) * 100}%; height: ${((end - start) / DAY) * 100}%`;
	const range = (start: number, end: number) =>
		m.calendar_range({
			from: showTime(clockAt(start)),
			to: showTime(clockAt(end))
		});
</script>

<div
	bind:this={box}
	class={['hours', scroll, { single: wide }]}
	style:--days={days.length}
	data-scroller={scroll === 'box' ? '' : undefined}
	role="group"
	aria-label={m.calendar_hours_label()}
>
	<div class="head" bind:this={head}>
		{#if !wide}
			<div class="row names">
				<span></span>
				{#each days as day (day)}
					<button
						type="button"
						class={{ today: day === board.today, sunday: weekdayOf(day) === 6 }}
						aria-current={day === board.today ? 'date' : undefined}
						aria-label={m.calendar_open_day({ date: formatNearDay(day, board.today) })}
						onclick={() => onopen(day)}
					>
						{formatWeekday(day).slice(0, 3)}
						<b>{Number(day.slice(8))}</b>
					</button>
				{/each}
			</div>
		{/if}
		<div class="row whole">
			<span>{m.calendar_all_day()}</span>
			{#each columns as { day, whole } (day)}
				<ul class={{ target: board.drag.at(day, 'whole') }} data-whole={day}>
					{#each whole as entry (entry.key)}<Chip {entry} {day} />{/each}
				</ul>
			{/each}
		</div>
	</div>
	<div class="row body" bind:this={body}>
		<div class="scale">
			{#each { length: 23 }, index}
				{const at = $derived((index + 1) * 60)}
				{#if !(showsToday && Math.abs(at - minute) < 25)}
					<span style:top="{(at / DAY) * 100}%" aria-hidden="true">{showTime(clockAt(at))}</span>
				{/if}
			{/each}
			{#if showsToday}
				<strong style:top="{(minute / DAY) * 100}%">
					<span class="sr-only">{m.calendar_now({ time: clock })}</span>
					<span aria-hidden="true">{clock}</span>
				</strong>
			{/if}
		</div>
		{#each columns as { day, segments, places, change } (day)}
			{const drop = $derived(board.drag.at(day, 'hours'))}
			<!-- The button for a new event does the same as a click on empty hours. -->
			<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
			<ul
				class={['column', { today: day === board.today }]}
				data-hours={day}
				aria-label={formatNearDay(day, board.today)}
				onclick={(event) => choose(event, day)}
				{@attach board.drag.draw(
					() => day,
					({ date, start, end }) => onnew({ date, start: start ?? 0, end: end ?? 60 })
				)}
			>
				{#each segments as segment, index (segment.entry.key)}
					<HourBlock {segment} {day} place={places[index]} {wide} />
				{/each}
				{#if change?.skipped}
					{#each change.hours as hour (hour)}
						<li class="skipped" style={spot(minutesInto(hour), minutesInto(hour) + 60)}></li>
					{/each}
				{/if}
				{#if day === board.today}
					<li class="now" style:top="{(minute / DAY) * 100}%" aria-hidden="true"></li>
				{/if}
				{#if drop && typeof drop.slot.start === 'number'}
					{const start = $derived(typeof drop.slot.start === 'number' ? drop.slot.start : 0)}
					{const end = $derived(drop.slot.end ?? start + drop.source.length)}
					<li
						class={['ghost', { drawn: drop.mode === 'new' }]}
						style={spot(Math.max(0, start), Math.min(DAY, end))}
						style:--soft={areaTones[board.areaOf(drop.source)?.color ?? 'gray'].soft}
						aria-hidden="true"
					>
						{#if drop.source.title}<b>{drop.source.title}</b>{/if}
						{range(start, end)}
					</li>
				{/if}
			</ul>
		{/each}
	</div>
</div>
{#each changes as { hours, skipped }, index (index)}
	{const names = $derived({ hours: hours.map(showTime).join(', ') })}
	<p class="mt-3 text-caption text-ink-soft">
		{skipped ? m.calendar_hour_skipped(names) : m.calendar_hour_twice(names)}
	</p>
{/each}

<style>
	.hours {
		--scale: 3.625rem;
		--hour: 2.75rem;
		--least: 0px;
		position: relative;
		user-select: none;
	}
	.box {
		max-height: max(26rem, calc(100dvh - 13.5rem));
		overflow: auto;
		overscroll-behavior: contain;
		scrollbar-width: thin;
	}
	.row {
		display: grid;
		grid-template-columns: var(--scale) repeat(var(--days), minmax(var(--least), 1fr));
	}
	.box .head {
		position: sticky;
		z-index: 7;
		top: 0;
		background: var(--color-grid-head);
	}
	.names button {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 0.375rem;
		min-height: 2.875rem;
		padding-bottom: 0.25rem;
		border-radius: 0.875rem;
		color: var(--color-ink-soft);
		font-size: 0.9375rem;
		font-weight: 600;
	}
	.names button:focus-visible {
		outline-offset: -3px;
	}
	.names b {
		display: grid;
		place-items: center;
		min-width: 2.375rem;
		height: 2.375rem;
		border-radius: 50%;
		color: var(--color-ink);
		font-size: 1.25rem;
		font-weight: 700;
		font-variant-numeric: tabular-nums;
	}
	.names .sunday,
	.names .sunday b {
		color: var(--color-holiday);
	}
	.names .today b {
		background: var(--color-signal);
		color: var(--color-on-ink);
	}
	.whole {
		min-height: 2.5rem;
		border-block: 1px solid color-mix(in srgb, var(--color-ink) 10%, transparent);
	}
	.whole > span {
		padding-top: 0.625rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 600;
		letter-spacing: -0.02em;
	}
	.whole ul {
		display: grid;
		align-content: start;
		gap: 0.1875rem;
		min-width: 0;
		max-height: 7.5rem;
		padding: 0.375rem 0.125rem;
		border-radius: 0.75rem;
		overflow-y: auto;
		scrollbar-width: thin;
	}
	.whole .target {
		background: color-mix(in srgb, var(--color-ink) 8%, transparent);
	}
	.body {
		position: relative;
		height: calc(var(--hour) * 24);
	}
	.scale {
		position: relative;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-variant-numeric: tabular-nums;
	}
	.scale > * {
		position: absolute;
		transform: translateY(-50%);
	}
	.scale strong {
		z-index: 4;
		right: 0.125rem;
		padding: 0.1875rem 0.4375rem;
		border-radius: 0.6875rem;
		background: var(--color-signal);
		color: var(--color-on-ink);
		font-weight: 700;
	}
	.column {
		position: relative;
		border-left: 1px solid color-mix(in srgb, var(--color-ink) 9%, transparent);
		background: repeating-linear-gradient(
			color-mix(in srgb, var(--color-ink) 9%, transparent) 0 1px,
			#0000 1px calc(100% / 24)
		);
		cursor: cell;
	}
	.column.today {
		background-color: color-mix(in srgb, var(--color-raise) 59%, transparent);
	}
	.now {
		position: absolute;
		z-index: 3;
		inset-inline: 0;
		height: 2px;
		margin-top: -1px;
		background: var(--color-signal);
		pointer-events: none;
	}
	.skipped {
		position: absolute;
		inset-inline: 0;
		background: repeating-linear-gradient(
			-45deg,
			color-mix(in srgb, var(--color-ink) 12%, transparent) 0 1px,
			#0000 1px 8px
		);
		pointer-events: none;
	}
	.ghost {
		position: absolute;
		z-index: 4;
		inset-inline: 2px;
		padding: 0.3125rem 0.5625rem;
		border-radius: var(--radius-block);
		background: var(--soft);
		box-shadow:
			0 14px 24px -10px #00000070,
			inset 0 0 0 1.5px color-mix(in srgb, var(--color-ink) 20%, transparent);
		font-size: 0.8125rem;
		line-height: 1.25;
		overflow: hidden;
		pointer-events: none;
		font-variant-numeric: tabular-nums;
	}
	.ghost b {
		display: block;
		font-size: 0.875rem;
		font-weight: 650;
		overflow-wrap: anywhere;
	}
	.ghost.drawn {
		background: color-mix(in srgb, var(--color-ink) 90%, transparent);
		color: var(--color-on-ink);
		font-weight: 600;
	}
	/* A week keeps columns that can be read, and moves sideways inside its box. */
	@media (width < 48rem) {
		.hours {
			--scale: 3.5rem;
			--hour: 3.25rem;
		}
		.hours:not(.single) {
			--least: 6.25rem;
			/* Ends above the bar of the app. */
			max-height: max(22rem, calc(100dvh - 21rem));
		}
		.hours:not(.single) :is(.head, .body) {
			width: max-content;
			min-width: 100%;
		}
		.hours:not(.single) .row {
			grid-template-columns: var(--scale) repeat(var(--days), var(--least));
		}
		/* The hours stay in sight while the days move. */
		.hours:not(.single) .row > :first-child {
			position: sticky;
			z-index: 5;
			left: 0;
			background: var(--color-grid-head);
		}
		/* The page scrolls, so nothing has to be left out. */
		.single .whole ul {
			max-height: none;
		}
		.single .whole :global(.chip-entry) {
			height: 2.75rem;
			padding-left: 0.75rem;
			border-radius: var(--radius-block);
			font-size: 0.9375rem;
		}
	}
</style>
