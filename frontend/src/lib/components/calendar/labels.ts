import type { NewForm } from '#lib/calendar/new-form.js';
import { m } from '#lib/paraglide/messages.js';

/** The name of each field, as the form shows it. */
export const eventLabels: Record<keyof NewForm, () => string> = {
	kind: m.event_kind,
	title: m.event_title,
	notes: m.event_notes,
	areaId: m.event_area,
	allDay: m.event_all_day,
	startDate: m.event_start_date,
	startTime: m.event_start_time,
	endDate: m.event_end_date,
	endTime: m.event_end_time,
	schedule: m.event_repeats,
	repeat: m.event_repeats
};
