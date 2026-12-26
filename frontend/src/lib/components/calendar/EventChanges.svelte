<script lang="ts">
	import { patchEventOccurrence, type CalendarEvent } from '#lib/api/calendar.js';
	import { whenText } from '#lib/calendar/describe.js';
	import { minutesInto } from '#lib/calendar/hours.js';
	import { rememberFocus } from '#lib/data/focus.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { formatNearDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import CalendarError from './CalendarError.svelte';

	let { event, today }: { event: CalendarEvent; today: string } = $props();

	const action = new Action();
	let heading = $state<HTMLElement>();
	const rows = $derived(
		event.changes.map(({ occurrenceDate, cancelled, move }) => {
			const date = formatNearDay(occurrenceDate, today);
			const start = move?.startTime ? minutesInto(move.startTime) : null;
			const to = move ? whenText({ date: move.startDate, start }, today) : '';
			return {
				occurrenceDate,
				cancelled,
				text: cancelled ? m.event_change_cancelled({ date }) : m.event_change_moved({ date, to })
			};
		})
	);

	async function restore(date: string, cancelled: boolean) {
		// The row goes away, and maybe the whole list with it.
		const restoreFocus = rememberFocus(() => heading);
		await action.run(() =>
			patchEventOccurrence(event.id, date, cancelled ? { cancelled: false } : { move: null })
		);
		await restoreFocus();
	}
</script>

{#if rows.length > 0}
	<div class="mt-5 border-t border-hairline pt-4">
		<h3 bind:this={heading} tabindex="-1" class="text-caption font-semibold">
			{m.event_changes()}
		</h3>
		<ul class="mt-1">
			{#each rows as { occurrenceDate, cancelled, text } (occurrenceDate)}
				<li class="flex min-h-12 items-center gap-3">
					<span class="min-w-0 flex-1 text-caption">{text}</span>
					<button
						type="button"
						class="button-quiet shrink-0 px-1! text-caption"
						aria-disabled={action.pending}
						aria-label="{m.event_restore_date()}: {text}"
						onclick={() => void restore(occurrenceDate, cancelled)}
					>
						{m.event_restore_date()}
					</button>
				</li>
			{/each}
		</ul>
	</div>
{/if}
<CalendarError error={action.error} />
