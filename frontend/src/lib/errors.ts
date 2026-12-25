import { ApiError } from '#lib/api/client.js';
import { m } from '#lib/paraglide/messages.js';

const byCode: Record<string, () => string> = {
	not_found: m.error_not_found,
	invalid_title: m.error_title,
	invalid_notes: m.error_notes,
	invalid_date: m.error_date,
	date_in_future: m.error_future,
	invalid_recurrence: m.error_recurrence,
	invalid_recurrence_rule: m.error_recurrence,
	area_archived: m.error_area_archived,
	milestone_archived: m.error_milestone_archived,
	task_archived: m.error_task_archived,
	invalid_focus: m.error_focus,
	invalid_focus_task: m.error_focus,
	invalid_focus_date: m.error_focus,
	invalid_mood_tags: m.error_mood_tags,
	invalid_note: m.error_log_note,
	invalid_gratitude: m.error_gratitude
};

/** Says what went wrong in the user's language, and what to do about it. */
export function errorText(error: unknown): string {
	if (!(error instanceof ApiError)) return m.error_unknown();
	if (error.isUnauthenticated) return m.error_session();
	if (error.kind === 'timeout') return m.error_timeout();
	if (error.kind === 'network') return m.error_network();
	return (byCode[error.code ?? ''] ?? m.error_unknown)();
}
