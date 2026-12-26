import { pathSegment, request, type ApiOptions } from './client';
import type { OccurrenceStatus } from './tasks';

/**
 * When an event is, on the user's own days and clock. A day runs from 03:00 to 03:00, so 01:00 on
 * Friday has the date of Thursday. The instants are in UTC.
 */
export type EventTiming =
	| {
			allDay: false;
			startDate: string;
			/** HH:MM, like endTime. */
			startTime: string;
			endDate: string;
			endTime: string;
			startsAt: string;
			endsAt: string;
	  }
	| {
			allDay: true;
			startDate: string;
			startTime: null;
			/** The last day, included. */
			endDate: string;
			endTime: null;
			startsAt: null;
			endsAt: null;
	  };

/** An occurrence that differs from its event. */
export type EventChange = {
	/** The date that the rule gives it, also when it was moved. */
	occurrenceDate: string;
	cancelled: boolean;
	move: EventTiming | null;
};

/** The times of a repeating event are those of its first occurrence. */
export type CalendarEvent = EventTiming & {
	id: string;
	title: string;
	notes: string;
	areaId: string | null;
	recurrenceRule: string | null;
	changes: EventChange[];
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type CreateEventInput = {
	title: string;
	/** Markdown of at most 10,000 characters. */
	notes?: string;
	areaId?: string | null;
	allDay?: boolean;
	startDate: string;
	/** HH:MM. An event that is not all day needs both times. */
	startTime?: string | null;
	/** The start date when it is left out. */
	endDate?: string;
	endTime?: string | null;
	/** The start date must be one of its dates. */
	recurrenceRule?: string | null;
};

export type PatchEventInput = Partial<CreateEventInput> & { archived?: boolean };

export type PatchEventOccurrenceInput = {
	cancelled?: boolean;
	/** Null puts the occurrence back where the rule has it. */
	move?: Pick<Partial<CreateEventInput>, 'startDate' | 'startTime' | 'endDate' | 'endTime'> | null;
};

export type EventPage = { events: CalendarEvent[]; nextCursor: string | null };

/** An event, or one occurrence of a repeating event. */
export type CalendarEventItem = EventTiming & {
	id: string;
	title: string;
	areaId: string | null;
	/** What patchEventOccurrence takes. Null for an event that happens once. */
	occurrenceDate: string | null;
	moved: boolean;
};

/** A planned one-off task, or one occurrence of a recurring task. */
export type CalendarTask = {
	id: string;
	title: string;
	/** For a task of a milestone the area of its goal. */
	areaId: string | null;
	milestoneId: string | null;
	/** A one-off task is open or done. */
	status: OccurrenceStatus;
	/** The day it is on now. */
	date: string;
	/** HH:MM. All four are null for an occurrence without hours. */
	startTime: string | null;
	endTime: string | null;
	startsAt: string | null;
	endsAt: string | null;
	/** What setOccurrenceStatus and planOccurrence take. Null for a one-off task. */
	occurrenceDate: string | null;
	moved: boolean;
};

export type Deadline = {
	id: string;
	title: string;
	areaId: string | null;
	date: string;
	done: boolean;
} & (
	| { type: 'task'; goalId: null }
	/** The goalId of a goal is its own ID. */
	| { type: 'goal' | 'milestone'; goalId: string }
);

export type Calendar = {
	from: string;
	to: string;
	/** By day, those of whole days first. */
	events: CalendarEventItem[];
	/** By day, those without hours first. */
	tasks: CalendarTask[];
	deadlines: Deadline[];
};

/** At most 62 days, both ends included. */
export function getCalendar(range: { from: string; to: string }, options?: ApiOptions) {
	return request<Calendar>('/calendar', { ...options, query: range });
}

/** The last changed first. Mostly to find archived events. */
export function listEvents(
	query: { archived?: boolean; limit?: number; cursor?: string } = {},
	options?: ApiOptions
) {
	return request<EventPage>('/calendar/events', { ...options, query });
}

export async function getEvent(id: string, options?: ApiOptions) {
	return request<CalendarEvent>(`/calendar/events/${pathSegment(id)}`, options);
}

export function createEvent(body: CreateEventInput, options?: ApiOptions) {
	return request<CalendarEvent>('/calendar/events', { ...options, method: 'POST', body });
}

/** Changes every occurrence of a repeating event. Dates and times that are not sent stay. */
export async function patchEvent(id: string, body: PatchEventInput, options?: ApiOptions) {
	return request<CalendarEvent>(`/calendar/events/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

/** Moves or cancels one occurrence, named by its occurrenceDate. */
export async function patchEventOccurrence(
	id: string,
	occurrenceDate: string,
	body: PatchEventOccurrenceInput,
	options?: ApiOptions
) {
	return request<CalendarEvent>(
		`/calendar/events/${pathSegment(id)}/occurrences/${pathSegment(occurrenceDate)}`,
		{ ...options, method: 'PATCH', body }
	);
}
