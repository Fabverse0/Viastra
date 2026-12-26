<script lang="ts">
	import { untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { getCalendar } from '#lib/api/calendar.js';
	import { getFocusDays, type Task } from '#lib/api/tasks.js';
	import {
		calendarQuery,
		readAddress,
		readChoices,
		writeChoices,
		type Address
	} from '#lib/calendar/address.js';
	import { setBoard, type Board } from '#lib/calendar/board.js';
	import { whenText } from '#lib/calendar/describe.js';
	import { Drag } from '#lib/calendar/drag.svelte.js';
	import { collectEntries, isGoal, isShown, type Entry } from '#lib/calendar/entries.js';
	import { calendarError } from '#lib/calendar/errors.js';
	import { defaultSpan, type Span } from '#lib/calendar/event-form.js';
	import { clockAt, minutesInto, showTime } from '#lib/calendar/hours.js';
	import { accepts, moveEntry, moveTask, type Change, type Slot } from '#lib/calendar/moves.js';
	import { monthDays, monthOf, weekDays } from '#lib/calendar/range.js';
	import { Ticks } from '#lib/calendar/ticks.svelte.js';
	import { showUndo } from '#lib/calendar/undo.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Agenda from '#lib/components/calendar/Agenda.svelte';
	import AreaFilter from '#lib/components/calendar/AreaFilter.svelte';
	import CalendarHeader from '#lib/components/calendar/CalendarHeader.svelte';
	import DayPanel from '#lib/components/calendar/DayPanel.svelte';
	import DragLabel from '#lib/components/calendar/DragLabel.svelte';
	import EventEditor from '#lib/components/calendar/EventEditor.svelte';
	import HourGrid from '#lib/components/calendar/HourGrid.svelte';
	import MiniMonth from '#lib/components/calendar/MiniMonth.svelte';
	import MonthGrid from '#lib/components/calendar/MonthGrid.svelte';
	import NewEvent from '#lib/components/calendar/NewEvent.svelte';
	import PlanDialog from '#lib/components/calendar/PlanDialog.svelte';
	import Unscheduled from '#lib/components/calendar/Unscheduled.svelte';
	import WeekStrip from '#lib/components/calendar/WeekStrip.svelte';
	import type { PlanTarget } from '#lib/components/calendar/types.js';
	import { now } from '#lib/data/clock.svelte.js';
	import { refreshAll, useResource } from '#lib/data/resource.svelte.js';
	import { noteSignedOut } from '#lib/data/session.svelte.js';
	import { LAST_DAY, currentDay, formatClock } from '#lib/dates.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { m } from '#lib/paraglide/messages.js';
	import { goalLookupOf } from '#lib/tasks/goal-lookup.svelte.js';
	import { stampDays } from '#lib/timeline/period.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const userId = untrack(() => data.user.id);
	const lookup = goalLookupOf(userId);
	const wide = new MediaQuery('min-width: 48rem');
	/** Room for the month and the tasks beside the calendar. */
	const roomy = new MediaQuery('min-width: 75rem');

	const today = $derived(currentDay(data.user.timeZone, now()));
	const minute = $derived(minutesInto(formatClock(now(), data.user.timeZone).replace('.', ':')));
	let choices = $state.raw(readChoices(userId));
	const address = $derived(
		readAddress(page.url.searchParams, {
			view: choices.view ?? (wide.current ? 'week' : 'month'),
			date: today
		})
	);
	const view = $derived(address.view);
	const date = $derived(address.date);
	const month = $derived(monthOf(date));

	const areas = useResource((signal) => listAllAreas({ signal }));
	const active = $derived((areas.data ?? []).filter(({ archivedAt }) => archivedAt === null));
	// An area that went to the archive has no box any more to show it again.
	const hidden = $derived(
		choices.hidden.filter((id) => id === '' || active.some((area) => area.id === id))
	);

	// Six weeks hold every week and day of the month, so only another month has to load.
	const calendar = useResource(
		async (signal) => {
			const days = monthDays(`${month}-01`);
			const from = days[0] < '2000-01-01' ? '2000-01-01' : days[0];
			const to = days[41] > LAST_DAY ? LAST_DAY : days[41];
			const [calendar, focus] = await Promise.all([
				getCalendar({ from, to }, { signal }),
				// Only for the stamps, which the calendar can do without.
				getFocusDays({ from, to }, { signal }).catch(() => ({ days: [] }))
			]);
			return { calendar, stamps: stampDays(focus.days) };
		},
		() => month
	);
	const entries = $derived(
		calendar.data
			? collectEntries(calendar.data.calendar).filter((entry) => isShown(entry, hidden))
			: []
	);
	const stamps = $derived(calendar.data?.stamps ?? []);
	const loaded = $derived(calendar.data !== undefined);

	function go(next: Address, replace: boolean) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/calendar')}?${calendarQuery(next)}`, { replace, reset: false });
	}

	function show(change: { view?: Address['view']; date?: string }) {
		const next = { view, date, ...change };
		if (next.view === view && next.date === date) return;
		if (change.view) {
			choices = { ...choices, view: change.view };
			writeChoices(userId, choices);
		}
		// Going back leads to another view or month, not through every day that was tapped.
		go(next, next.view === view && view === 'month' && monthOf(next.date) === month);
	}

	let todayJumps = $state(0);
	function showToday() {
		todayJumps++;
		show({ date: today });
	}

	function hide(ids: string[]) {
		choices = { ...choices, hidden: ids };
		writeChoices(userId, choices);
	}

	/** Shows where something new or moved went, without leaving the view. */
	function follow(day?: string) {
		if (day && day !== date) go({ view, date: day }, true);
	}

	let creator = $state<{ start: (at?: Span) => void }>();
	let planning = $state.raw<PlanTarget>();

	type Editor = {
		id: string;
		occurrenceDate: string | null;
		open: boolean;
		changed: boolean;
		title: string;
	};
	/** The open one, and closed ones with text that is not saved yet. */
	let editors = $state<Editor[]>([]);

	function edit(id: string, occurrenceDate: string | null) {
		const known = editors.find((editor) => editor.id === id);
		if (known) Object.assign(known, { occurrenceDate, open: true });
		else editors.push({ id, occurrenceDate, open: true, changed: false, title: '' });
	}

	function closeEditor(editor: Editor) {
		if (!editor.changed) editors = editors.filter(({ id }) => id !== editor.id);
		if (address.event === editor.id) go({ view, date }, true);
	}

	// Search and links in notes name an event in the address.
	let linked: string | undefined;
	afterNavigate(({ to }) => {
		const { event } = readAddress(to?.url.searchParams ?? page.url.searchParams, { view, date });
		if (event === linked) return;
		const previous = linked;
		linked = event;
		const editor = editors.find(({ id }) => id === previous);
		if (editor) {
			if (editor.changed) editor.open = false;
			else editors = editors.filter(({ id }) => id !== previous);
		}
		if (event) edit(event, null);
	});

	function showLinked(id: string, day: string) {
		if (address.event === id && !page.url.searchParams.has('date')) {
			go({ view, date: day, event: id }, true);
		}
	}

	function plan(entry: Exclude<Entry, { kind: 'event' }>, day: string) {
		const { id, title, hours } = entry;
		const proposed = defaultSpan(day, today, minute);
		planning = {
			id,
			title,
			occurrenceDate: entry.kind === 'task' ? entry.item.occurrenceDate : null,
			date: hours ? entry.firstDay : day,
			start: hours?.start ?? proposed.start,
			end: hours?.end ?? proposed.end,
			hasHours: hours !== null || entry.kind === 'deadline',
			entry
		};
	}

	function planTask({ id, title }: Task, day = date < today ? today : date) {
		planning = {
			id,
			title,
			occurrenceDate: null,
			...defaultSpan(day, today, minute),
			hasHours: true
		};
	}

	/** Saves something that was dropped, and says so in a message that can take it back. */
	async function carryOut({ save, undo }: Change, text: string) {
		try {
			await save();
			showUndo(text, undo);
		} catch (error) {
			noteSignedOut(error);
			toast.show({ text: calendarError(error) });
		}
		await refreshAll();
	}

	async function drop(entry: Entry, slot: Slot) {
		const { title, hours, firstDay } = entry;
		const start = slot.start === undefined ? (hours?.start ?? null) : slot.start;
		const isSame =
			slot.date === firstDay &&
			start === (hours?.start ?? null) &&
			(slot.end === undefined || slot.end === hours?.end);
		if (isSame && entry.kind !== 'deadline') return;
		const change = moveEntry(entry, slot);
		const when = whenText({ date: slot.date, start }, today);
		const text =
			slot.end !== undefined
				? m.calendar_resized({ title, time: showTime(clockAt(slot.end)) })
				: entry.kind === 'deadline'
					? m.calendar_scheduled({ title, when })
					: m.calendar_moved({ title, when });
		await carryOut(change, change.single ? m.calendar_others_stay({ text }) : text);
	}

	async function dropTask(task: Task, slot: Slot) {
		// A date of the month says nothing about the hour.
		if (typeof slot.start !== 'number') return planTask(task, slot.date);
		const when = whenText(slot, today);
		await carryOut(moveTask(task, slot), m.calendar_scheduled({ title: task.title, when }));
	}

	const board: Board = {
		get today() {
			return today;
		},
		areaOf: ({ areaId }) => areas.data?.find(({ id }) => id === areaId),
		open: (entry, day) => {
			if (entry.kind === 'event') edit(entry.id, entry.item.occurrenceDate);
			else if (isGoal(entry)) {
				void goto(resolve('/(app)/goals/[id]', { id: entry.item.goalId ?? entry.id }));
			} else plan(entry, day);
		},
		ticks: new Ticks(),
		drag: new Drag(),
		sourceOf: (entry, offset = 0) => {
			const { key, title, areaId, hours } = entry;
			if (!(['hours', 'whole', 'month'] as const).some((place) => accepts(entry, place))) {
				return null;
			}
			return {
				key,
				title,
				areaId,
				length: hours ? hours.end - hours.start : 60,
				accepts: (place) => accepts(entry, place),
				offset
			};
		},
		drop
	};
	setBoard(board);

	const unsaved = $derived(editors.filter(({ open, changed }) => !open && changed));
</script>

<!-- Also while the areas load, or empty hours would ignore a tap. -->
{#snippet create()}
	<NewEvent
		bind:this={creator}
		areas={active}
		{today}
		{userId}
		span={defaultSpan(date, today, minute)}
		compact={!wide.current}
		oncreated={follow}
	/>
{/snippet}

{#snippet calendarView()}
	<ErrorNote error={calendar.error} stale={loaded} onretry={calendar.reload} />
	{#if view === 'agenda'}
		{#key date}<Agenda {date} {hidden} />{/key}
	{:else if view === 'month'}
		<MonthGrid {date} {entries} {stamps} onselect={(day: string) => show({ date: day })} />
	{:else}
		{#key view}
			<HourGrid
				days={view === 'day' ? [date] : weekDays(date)}
				{entries}
				{loaded}
				timeZone={data.user.timeZone}
				todayJump={!wide.current && view === 'week' && date === today ? todayJumps : 0}
				scroll={view === 'day' && !wide.current ? 'page' : 'box'}
				onopen={(day: string) => show({ view: 'day', date: day })}
				onnew={(span: Span) => creator?.start(span)}
			/>
		{/key}
	{/if}
	{#if view !== 'agenda' && !loaded && calendar.error === undefined}
		<p class="loading" role="status">{m.loading()}</p>
	{/if}
{/snippet}

{#snippet dayPanel()}
	<DayPanel
		{date}
		{entries}
		{loaded}
		stamped={stamps.includes(date)}
		small={wide.current}
		onhours={() => show({ view: 'day' })}
	/>
{/snippet}

{#snippet lists()}
	<Unscheduled
		{view}
		{hidden}
		{lookup}
		draggable={roomy.current}
		onpick={(task: Task) => planTask(task)}
		ondrop={dropTask}
	/>
	<AreaFilter areas={active} {hidden} onchange={hide} />
{/snippet}

<CalendarHeader
	{view}
	{date}
	{today}
	wide={wide.current}
	onshow={show}
	ontoday={showToday}
	{create}
/>

{#each unsaved as editor (editor.id)}
	<p class="mb-3 flex flex-wrap items-center gap-x-3 rounded-block bg-wash py-1 pr-2 pl-4">
		<span class="min-w-0 flex-1 wrap-anywhere">{m.event_unsaved({ title: editor.title })}</span>
		<button type="button" class="button-quiet" onclick={() => edit(editor.id, null)}>
			{m.event_resume()}
		</button>
	</p>
{/each}
<ErrorNote error={areas.error} stale={areas.data !== undefined} onretry={areas.reload} />

<div class={['layout', { roomy: roomy.current }]}>
	{#if roomy.current}
		<aside class="stack">
			<section class="card">
				{#if view === 'month'}
					{@render dayPanel()}
				{:else}
					<MiniMonth
						{date}
						{entries}
						{stamps}
						heading
						onselect={(day: string) => show({ date: day })}
					/>
				{/if}
			</section>
			{@render lists()}
		</aside>
		<div class="card main">{@render calendarView()}</div>
	{:else if wide.current}
		<div class="card main">{@render calendarView()}</div>
		<div class="grid grid-cols-2 items-start gap-3.5">
			{#if view === 'month'}<section class="card col-span-2">{@render dayPanel()}</section>{/if}
			{@render lists()}
		</div>
	{:else}
		{#if view === 'month'}
			<div class="card month">
				<ErrorNote error={calendar.error} stale={loaded} onretry={calendar.reload} />
				<MiniMonth {date} {entries} {stamps} onselect={(day: string) => show({ date: day })} />
			</div>
			<section class="px-1 py-1">{@render dayPanel()}</section>
		{:else if view === 'day'}
			<div>
				<WeekStrip {date} onselect={(day: string) => show({ date: day })} />
				<div class="card main mt-2">{@render calendarView()}</div>
			</div>
		{:else if view === 'week'}
			<div class="card main">{@render calendarView()}</div>
		{:else}
			<div>{@render calendarView()}</div>
		{/if}
		{@render lists()}
	{/if}
</div>

<DragLabel />
{#each editors as editor (editor.id)}
	<EventEditor
		id={editor.id}
		occurrenceDate={editor.occurrenceDate}
		areas={areas.data ?? []}
		{today}
		{userId}
		bind:open={editor.open}
		bind:changed={editor.changed}
		bind:title={editor.title}
		onloaded={(day: string) => showLinked(editor.id, day)}
		onsaved={follow}
		onclose={() => closeEditor(editor)}
	/>
{/each}
{#if planning}
	{#key planning}
		<PlanDialog target={planning} onclose={() => (planning = undefined)} onsaved={follow} />
	{/key}
{/if}

<style>
	.layout,
	.stack {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 0.875rem;
	}
	.roomy {
		grid-template-columns: 19.875rem minmax(0, 1fr);
	}
	.main {
		position: relative;
		padding: 1.125rem;
	}
	.stack > :global(.card) {
		padding: 1.125rem;
	}
	/* Only for a load that takes a moment, so that it does not flash. */
	.loading {
		position: absolute;
		z-index: 8;
		inset: auto 0 1rem;
		width: fit-content;
		margin-inline: auto;
		padding: 0.5rem 1rem;
		border-radius: var(--radius-block);
		background: var(--color-sheet);
		box-shadow: 0 0 0 1px var(--color-hairline);
		font-size: 0.875rem;
		font-weight: 550;
		animation: appear 150ms 300ms backwards;
	}
	@keyframes appear {
		from {
			opacity: 0;
		}
	}
	.month {
		padding: 0.75rem 0.625rem 0.625rem;
	}
	@media (width < 48rem) {
		.main {
			padding: 0.625rem 0.5rem 0.75rem 0.75rem;
		}
	}
</style>
