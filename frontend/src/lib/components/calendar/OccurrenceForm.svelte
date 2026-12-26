<script lang="ts">
	import { patchEventOccurrence, type CalendarEvent } from '#lib/api/calendar.js';
	import { whenText } from '#lib/calendar/describe.js';
	import { endsTooEarly, occurrenceTimes, type Times } from '#lib/calendar/event-form.js';
	import { minutesInto } from '#lib/calendar/hours.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { formatNearDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import CalendarError from './CalendarError.svelte';
	import TimeFields from './TimeFields.svelte';

	let {
		event,
		date,
		today,
		edited = $bindable(),
		onsaved
	}: {
		event: CalendarEvent;
		/** The date that the rule gives the occurrence. */
		date: string;
		today: string;
		/** What was typed. The parent keeps it while the other form is open. */
		edited: Times | undefined;
		/** Closes the form. The day is where the occurrence is now. */
		onsaved: (day: string) => void;
	} = $props();

	const action = new Action();
	const stored = $derived(occurrenceTimes(event, date));
	const times = $derived(edited ?? stored);
	const change = $derived(event.changes.find(({ occurrenceDate }) => occurrenceDate === date));
	const isMoved = $derived(change?.move !== null && change?.move !== undefined);
	const unchanged = $derived(JSON.stringify(times) === JSON.stringify(stored));

	const asMove = (times: Times) =>
		event.allDay ? { startDate: times.startDate, endDate: times.endDate } : { ...times };

	/** One change of this date, with a message that can take it back. */
	async function send(
		body: Parameters<typeof patchEventOccurrence>[2],
		back: Parameters<typeof patchEventOccurrence>[2],
		text: string,
		day: string
	) {
		const { id } = event;
		await action.run(
			() => patchEventOccurrence(id, date, body),
			() => {
				edited = undefined;
				onsaved(day);
				toast.show({
					text,
					undo: async () => {
						await patchEventOccurrence(id, date, back);
						await refreshAll();
					}
				});
			}
		);
	}

	function save(submit: SubmitEvent) {
		submit.preventDefault();
		if (unchanged || endsTooEarly({ ...times, allDay: event.allDay })) return;
		const { startDate, startTime } = times;
		const start = event.allDay ? null : minutesInto(startTime);
		const text = m.calendar_moved({
			title: event.title,
			when: whenText({ date: startDate, start }, today)
		});
		void send(
			{ move: asMove(times) },
			{ move: isMoved ? asMove(stored) : null },
			m.calendar_others_stay({ text }),
			startDate
		);
	}

	const cancel = () =>
		send(
			{ cancelled: true },
			{ cancelled: false },
			m.event_cancelled({ title: event.title, date: formatNearDay(stored.startDate, today) }),
			stored.startDate
		);

	const reset = () =>
		send(
			{ move: null },
			{ move: asMove(stored) },
			m.calendar_put_back({ title: event.title }),
			date
		);
</script>

<form onsubmit={save}>
	<p class="mb-4 text-caption text-ink-soft">
		{m.event_scope_one_detail({ date: formatNearDay(date, today) })}
	</p>
	<TimeFields {times} allDay={event.allDay} onchange={(next) => (edited = next)} />
	<CalendarError error={action.error} />
	<button class="button-solid mt-5 w-full" aria-disabled={action.pending || unchanged}>
		{action.pending ? m.saving() : m.event_save_one()}
	</button>
	<div class="mt-5 flex flex-wrap gap-2 border-t border-hairline pt-5">
		<button
			type="button"
			class="button"
			aria-disabled={action.pending}
			onclick={() => !action.pending && void cancel()}
		>
			{m.event_cancel_one()}
		</button>
		{#if isMoved}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => !action.pending && void reset()}
			>
				{m.event_reset_one()}
			</button>
		{/if}
	</div>
</form>
