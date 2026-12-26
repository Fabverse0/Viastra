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
	invalid_focus_date: m.error_focus_date,
	invalid_mood_tags: m.error_mood_tags,
	invalid_note: m.error_log_note,
	invalid_gratitude: m.error_gratitude,
	invalid_area_id: m.error_area,
	invalid_description: m.error_description,
	invalid_date_range: m.error_date_range,
	invalid_target_value: m.error_amount,
	invalid_entry_value: m.error_amount,
	invalid_manual_progress: m.error_manual_progress,
	invalid_unit: m.error_unit,
	invalid_entry_note: m.error_entry_note,
	future_entry_date: m.error_future,
	goal_not_loggable: m.error_not_loggable,
	order_outdated: m.error_order,
	invalid_content: m.error_inbox_content,
	already_processed: m.error_processed,
	item_archived: m.error_inbox_archived,
	stale_edit: m.error_stale_edit,
	invalid_evidence: m.error_evidence,
	invalid_linkedin_posted_on: m.error_future,
	document_too_large: m.error_document_size,
	server_starting: m.server_starting,
	outcome_unknown: m.error_timeout
};

/** Says what went wrong in the user's language, and what to do about it. */
export function errorText(error: unknown): string {
	if (!(error instanceof ApiError)) return m.error_unknown();
	if (error.isUnauthenticated) return m.error_session();
	if (error.kind === 'timeout') return m.error_timeout();
	if (error.kind === 'network') return m.error_network();
	const refused = error.kind === 'http' && error.status !== undefined && error.status < 500;
	return (byCode[error.code ?? ''] ?? (refused ? m.error_refused : m.error_unknown))();
}
