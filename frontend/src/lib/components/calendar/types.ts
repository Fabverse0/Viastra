import type { CalendarEvent, PatchEventInput } from '#lib/api/calendar.js';
import type { DeadlineEntry, TaskEntry } from '#lib/calendar/entries.js';
import type { EventForm } from '#lib/calendar/event-form.js';
import type { Draft } from '#lib/data/draft.svelte.js';

export type SeriesDraft = Draft<CalendarEvent, EventForm, PatchEventInput>;

/** A task to give hours, or one occurrence of a recurring task. */
export type PlanTarget = {
	id: string;
	title: string;
	occurrenceDate: string | null;
	/** Where the form opens. The minutes are after 03:00 of the date. */
	date: string;
	start: number;
	end: number;
	hasHours: boolean;
	/** When it is in the calendar already, so that it can be ticked. */
	entry?: TaskEntry | DeadlineEntry;
};
