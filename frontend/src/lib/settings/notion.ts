import { ApiError } from '#lib/api/client.js';
import type { NotionImportResult, NotionLeftOutReason } from '#lib/api/notion-import.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

const errors: Record<string, () => string> = {
	invalid_file: m.notion_invalid,
	unsupported_format: m.notion_wrong_format,
	file_too_large: m.notion_large,
	too_many_links: m.notion_links,
	import_timeout: m.notion_timeout,
	upload_failed: m.data_busy,
	server_busy: m.data_busy,
	import_in_progress: m.data_busy
};

export function notionError(error: unknown): string {
	if (error instanceof ApiError && error.code && Object.hasOwn(errors, error.code))
		return errors[error.code]();
	return errorText(error);
}

export const reasons: Record<NotionLeftOutReason, () => string> = {
	empty: m.notion_empty,
	too_long: m.notion_too_long,
	unreadable: m.notion_unreadable,
	unsafe_path: m.notion_unsafe,
	database_without_pages: m.notion_no_pages,
	duplicate: m.notion_duplicate
};

const lost = {
	images: m.notion_images,
	files: m.notion_files,
	brokenLinks: m.notion_broken,
	repaired: m.notion_repaired
};

/** What does not come along, without the parts of which there are none. */
export function lostParts(report: NotionImportResult) {
	return (Object.keys(lost) as (keyof typeof lost)[])
		.filter((key) => report[key] > 0)
		.map((key) => ({ key, label: lost[key](), count: report[key] }));
}
