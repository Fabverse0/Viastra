import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

const byCode: Record<string, () => string> = {
	already_decided: m.ai_error_decided,
	not_accepted: m.ai_error_not_accepted,
	area_archived: m.ai_error_area_archived,
	too_many_tokens: m.ai_error_too_many,
	token_inactive: m.ai_error_inactive,
	invalid_name: m.ai_error_name
};

/** The refusals of the AI pages, whose codes mean something else elsewhere in the app. */
export function aiErrorText(error: unknown): string {
	const code = error instanceof ApiError ? error.code : undefined;
	return (code !== undefined && byCode[code]?.()) || errorText(error);
}

/** Whether the server may have done the work although no answer arrived. */
export function isUnsure(error: unknown): boolean {
	return error instanceof ApiError && (error.kind === 'timeout' || error.kind === 'network');
}
