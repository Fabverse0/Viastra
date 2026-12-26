import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

const byCode: Record<string, () => string> = {
	occurrence_exists: m.calendar_error_exists,
	date_in_future: m.calendar_error_future,
	invalid_occurrence: m.calendar_error_occurrence,
	invalid_schedule: m.calendar_error_schedule,
	invalid_time: m.calendar_error_schedule,
	invalid_plan: m.calendar_error_schedule,
	invalid_recurrence: m.event_error_rule,
	event_archived: m.event_error_archived
};

/** What the calendar was refused, or undefined when the general text says it better. */
export function refusal(error: unknown): string | undefined {
	return error instanceof ApiError ? byCode[error.code ?? '']?.() : undefined;
}

export const calendarError = (error: unknown): string => refusal(error) ?? errorText(error);
