<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { ApiError } from '#lib/api/client.js';
	import { getEvent, patchEvent, type CalendarEvent } from '#lib/api/calendar.js';
	import { describeRule } from '#lib/tasks/describe.js';
	import { buildRule, parseRule } from '#lib/tasks/recurrence.js';
	import {
		endsTooEarly,
		occurrenceTimes,
		shownDate,
		type EventForm,
		type Times
	} from '#lib/calendar/event-form.js';
	import { showTime } from '#lib/calendar/hours.js';
	import { showUndo } from '#lib/calendar/undo.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action, useResource } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatDay } from '#lib/dates.js';
	import { choosableAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import CalendarError from './CalendarError.svelte';
	import EventChanges from './EventChanges.svelte';
	import EventDraft from './EventDraft.svelte';
	import EventFields from './EventFields.svelte';
	import { eventLabels } from './labels.js';
	import OccurrenceForm from './OccurrenceForm.svelte';
	import type { SeriesDraft } from './types.js';

	let {
		id: eventId,
		occurrenceDate,
		areas,
		today,
		userId,
		open = $bindable(),
		changed = $bindable(false),
		title = $bindable(''),
		onloaded,
		onsaved,
		onclose
	}: {
		id: string;
		/** The occurrence that was chosen. Null for an event that happens once, and for a link. */
		occurrenceDate: string | null;
		areas: Area[];
		today: string;
		userId: string;
		open: boolean;
		/** Whether something is typed that is not saved. The parent keeps this editor then. */
		changed?: boolean;
		title?: string;
		/** Called once, with the day to show. */
		onloaded?: (date: string) => void;
		/** Something was saved. Names the day, unless it is about many. */
		onsaved: (date?: string) => void;
		onclose: () => void;
	} = $props();

	const id = $props.id();
	const action = new Action();
	const event = useResource((signal) => getEvent(eventId, { signal }));
	let draft = $state.raw<SeriesDraft>();
	/** What was typed for one occurrence. This editor can be opened for another one later. */
	let edited = $state.raw<{ date: string | null; times: Times }>();
	// The series has a guard of its own, in EventDraft.
	guardUnsaved(() => {
		if (!event.data || !edited?.date) return false;
		const stored = occurrenceTimes(event.data, edited.date);
		return JSON.stringify(edited.times) !== JSON.stringify(stored);
	});
	let chosen = $state<'one' | 'all'>();
	const scope = $derived(chosen ?? (occurrenceDate === null || draft?.changed ? 'all' : 'one'));
	const repeats = $derived(event.data?.recurrenceRule !== null);
	/** An event cannot come back into an archived area. Empty for no area. */
	let restoreTo = $state('');
	const archivedArea = $derived(
		areas.find((area) => area.id === event.data?.areaId && area.archivedAt !== null)
	);
	const isGone = $derived(event.error instanceof ApiError && event.error.status === 404);

	$effect(() => {
		changed = draft?.changed ?? false;
		title = event.data?.title ?? '';
	});
	let isLoaded = false;
	$effect(() => {
		if (!event.data || isLoaded) return;
		isLoaded = true;
		onloaded?.(shownDate(event.data, today));
	});

	const customRule = $derived.by(() => {
		const rule = draft?.stored.recurrenceRule ?? null;
		return rule !== null && !parseRule(rule) ? rule : null;
	});
	/** Whether dates that were moved or called off may have to go back. */
	const invalidRange = $derived(draft ? endsTooEarly(draft.form, draft.changes) : false);
	const dropsChanges = $derived(
		(event.data?.changes.length ?? 0) > 0 &&
			['recurrenceRule', 'startDate', 'allDay'].some((field) => field in (draft?.changes ?? {}))
	);

	async function save(submit: SubmitEvent) {
		submit.preventDefault();
		if (!draft?.changed || action.pending || invalidRange) return;
		const mine = draft;
		await mine.save(action, (changes) => patchEvent(eventId, changes), {
			fresh: () => getEvent(eventId),
			saved: () => {
				if (mine.changed) return;
				open = false;
				onsaved(mine.stored.recurrenceRule === null ? mine.stored.startDate : undefined);
				toast.show({ text: m.saved() });
			}
		});
	}

	async function archive({ title }: CalendarEvent) {
		await action.run(
			() => patchEvent(eventId, { archived: true }),
			() => {
				open = false;
				showUndo(m.event_archived_toast({ title }), () => patchEvent(eventId, { archived: false }));
			}
		);
	}

	function restore() {
		const area = archivedArea && { areaId: restoreTo || null };
		void action.run(() => patchEvent(eventId, { archived: false, ...area }));
	}

	const schedules = { once: m.task_once, repeat: m.event_repeats, custom: m.event_custom_rule };

	function describe<Field extends keyof EventForm>(field: Field, value: EventForm[Field]): string {
		const other = { [field]: value } as Partial<EventForm>;
		if (other.repeat) return describeRule(buildRule(other.repeat), '');
		if (other.schedule) return schedules[other.schedule]();
		if (typeof value === 'boolean') return value ? m.event_all_day() : m.calendar_plan_hours();
		if (typeof value !== 'string') return '';
		if (field === 'areaId') {
			const area = areas.find((area) => area.id === value);
			return area ? areaLabel(area) : m.ui_no_area();
		}
		if (field === 'startDate' || field === 'endDate') return formatDay(value);
		return field === 'startTime' || field === 'endTime' ? showTime(value) : value;
	}
</script>

<Dialog
	bind:open
	title={m.event_edit()}
	onclose={() => {
		chosen = undefined;
		onclose();
	}}
>
	{#if event.data && draft}
		{const stored = $derived(event.data)}
		{#if stored.archivedAt !== null}
			<p>{m.event_archived()}</p>
			{#if archivedArea}
				<p id="{id}-why" class="mt-3 text-ink-soft">
					{m.event_restore_area({ name: archivedArea.name })}
				</p>
				<label for="{id}-area" class="mt-3 mb-1 block text-caption font-semibold">
					{m.event_area()}
				</label>
				<select id="{id}-area" class="field" aria-describedby="{id}-why" bind:value={restoreTo}>
					<option value="">{m.ui_no_area()}</option>
					{#each areas.filter((area) => area.archivedAt === null) as area (area.id)}
						<option value={area.id}>{area.name}</option>
					{/each}
				</select>
			{/if}
			<button type="button" class="button mt-4" aria-disabled={action.pending} onclick={restore}>
				{m.restore()}
			</button>
			<CalendarError error={action.error} />
		{:else}
			{#if repeats && occurrenceDate !== null}
				<div class="mb-4">
					<Tabs
						items={[
							{ value: 'one', label: m.event_scope_one() },
							{ value: 'all', label: m.event_scope_all() }
						]}
						value={scope}
						label={m.event_scope()}
						size="small"
						fill
						onchange={(next: 'one' | 'all') => (chosen = next)}
					/>
				</div>
			{/if}
			{#if repeats && occurrenceDate !== null && scope === 'one'}
				<p class="mb-1 text-heading wrap-anywhere">{stored.title}</p>
				<OccurrenceForm
					event={stored}
					date={occurrenceDate}
					{today}
					bind:edited={
						() => (edited?.date === occurrenceDate ? edited.times : undefined),
						(times: Times | undefined) => (edited = times && { date: occurrenceDate, times })
					}
					onsaved={(day: string) => {
						open = false;
						onsaved(day);
					}}
				/>
			{:else}
				<form onsubmit={save}>
					{#if repeats}
						<p class="mb-4 rounded-block bg-wash px-3.5 py-3 text-caption">
							{m.event_scope_all_detail()}
						</p>
					{/if}
					<EventFields
						bind:form={draft.form}
						areas={choosableAreas(areas, draft.stored.areaId ?? '')}
						{today}
						{customRule}
						{invalidRange}
						startsReading
					/>
					{#if dropsChanges}
						<p class="mt-4 text-caption text-ink-soft">{m.event_changes_drop()}</p>
					{/if}
					<DraftNotice {draft} labels={eventLabels} {describe} />
					<CalendarError error={action.error} />
					<button class="button-solid mt-5 w-full" aria-disabled={action.pending || !draft.changed}>
						{action.pending
							? m.saving()
							: draft.conflicts.length > 0
								? m.draft_save_mine()
								: repeats
									? m.event_save_all()
									: m.save()}
					</button>
				</form>
				{#if repeats}<EventChanges event={stored} {today} />{/if}
				<div class="mt-5 border-t border-hairline pt-5">
					<button
						type="button"
						class="button"
						aria-disabled={action.pending}
						onclick={() => void archive(stored)}
					>
						{m.archive()}
					</button>
				</div>
			{/if}
		{/if}
	{:else if isGone}
		<p class="py-2">{m.event_not_found()}</p>
	{:else}
		<div class="min-h-24">
			<ErrorNote error={event.error} onretry={event.reload} />
			{#if event.error === undefined}<p role="status">{m.loading()}</p>{/if}
		</div>
	{/if}
</Dialog>
{#if event.data}
	<EventDraft event={event.data} {userId} onready={(ready: SeriesDraft) => (draft = ready)} />
{/if}
