<script lang="ts">
	import type { Snippet } from 'svelte';
	import Stamp from '#lib/components/ui/Stamp.svelte';
	import { getBoard } from '#lib/calendar/board.js';
	import { dayTitle } from '#lib/calendar/describe.js';
	import { dayEntries, type Entry } from '#lib/calendar/entries.js';
	import { m } from '#lib/paraglide/messages.js';
	import EntryList from './EntryList.svelte';

	let {
		date,
		entries,
		loaded,
		stamped,
		small = false,
		onhours,
		children
	}: {
		date: string;
		entries: Entry[];
		/** Whether an empty day is known to be empty. */
		loaded: boolean;
		stamped: boolean;
		small?: boolean;
		onhours: () => void;
		/** Beside the title. */
		children?: Snippet;
	} = $props();

	const board = getBoard();
	const list = $derived(dayEntries(entries, date));
</script>

<div class="flex items-start gap-3">
	<div class="min-w-0 flex-1" aria-live="polite">
		<h2 class={small ? 'text-heading' : 'text-group'}>{dayTitle(date, board.today)}</h2>
		{#if stamped}<p class="mt-0.5 text-caption text-ink-soft">{m.calendar_stamped()}</p>{/if}
	</div>
	{#if stamped}
		<span class={['-my-1 block shrink-0', small ? 'w-20' : 'w-14.5']}><Stamp {date} /></span>
	{/if}
	{@render children?.()}
</div>
<div class="mt-2.5">
	{#if list.length > 0}
		<EntryList entries={list} day={date} {small} />
	{:else if loaded}
		<p class="py-2 text-ink-soft">{m.calendar_day_empty()}</p>
	{:else}
		<p role="status" class="py-2 text-ink-soft">{m.loading()}</p>
	{/if}
</div>
<button type="button" class="hours" onclick={onhours}>{m.calendar_show_hours()}</button>

<style>
	.hours {
		align-self: flex-start;
		min-height: 2.75rem;
		margin-top: 0.75rem;
		padding-inline: 1rem;
		border-radius: 1.375rem;
		background: var(--color-wash);
		font-size: 0.9375rem;
		font-weight: 600;
	}
	.hours:active {
		background: color-mix(in srgb, var(--color-ink) 12%, transparent);
	}
	@media (hover: hover) and (pointer: fine) {
		.hours:hover {
			background: color-mix(in srgb, var(--color-ink) 12%, transparent);
		}
	}
</style>
