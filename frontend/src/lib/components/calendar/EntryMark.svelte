<script lang="ts">
	import FlagIcon from 'phosphor-svelte/lib/FlagIcon';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { getBoard } from '#lib/calendar/board.js';
	import { isGoal, type Entry } from '#lib/calendar/entries.js';
	import { m } from '#lib/paraglide/messages.js';
	import Check from './Check.svelte';

	let { entry }: { entry: Entry } = $props();
	const board = getBoard();
	const area = $derived(board.areaOf(entry));
</script>

{#if isGoal(entry)}
	<FlagIcon weight="fill" size="0.9375rem" class="shrink-0" aria-hidden="true" />
{:else if board.ticks.canTick(entry, board.today)}
	{const task = $derived(entry)}
	<Check
		checked={board.ticks.isDone(entry)}
		label="{m.calendar_mark_done()}: {entry.title}"
		color={area?.color}
		onchange={(done: boolean) => board.ticks.set(task, done)}
	/>
{:else}
	<AreaIcon {area} size="0.9375rem" />
{/if}
