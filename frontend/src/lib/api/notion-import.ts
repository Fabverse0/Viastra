import { request, type ApiOptions } from './client';

/** The backend may take 10 minutes to receive the file and 5 to import it. */
const TIMEOUT_MS = 16 * 60_000;

export type NotionLeftOutReason =
	'empty' | 'too_long' | 'unreadable' | 'unsafe_path' | 'database_without_pages' | 'duplicate';

export type NotionImportResult = {
	dryRun: boolean;
	/** New notes. */
	notes: number;
	/** How many of the new notes are rows of a database. */
	fromDatabases: number;
	/** Pages that are notes already. They stay as they are. */
	existing: number;
	/** Images and other files are not stored. The note names them instead. */
	images: number;
	files: number;
	/** Links to pages that are not in the file. Only their text stays. */
	brokenLinks: number;
	/** New notes with characters that could not be read. */
	repaired: number;
	/** The first few new notes. */
	titles: string[];
	/** At most 100. */
	leftOut: { name: string; reason: NotionLeftOutReason }[];
	leftOutTotal: number;
};

/**
 * Makes notes of a "Markdown & CSV" export of Notion. It previews the import unless dryRun is
 * explicitly false. A page that came over before is left alone, so the same file can be sent again.
 *
 * Error codes: `import_in_progress`, `file_too_large`, `invalid_file`, `unsupported_format` for a
 * file without Markdown pages, and `too_many_links`. `upload_failed`, `server_busy`, and
 * `import_timeout` are worth another try.
 */
export function importNotion(
	file: Blob,
	{ dryRun = true, ...options }: ApiOptions & { dryRun?: boolean } = {}
) {
	return request<NotionImportResult>('/import/notion', {
		...options,
		method: 'POST',
		query: { dryRun },
		body: file,
		timeoutMs: TIMEOUT_MS
	});
}
