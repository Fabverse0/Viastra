import { ApiError, request, type ApiOptions } from './client';

/** The backend may take 10 minutes to receive the file and 5 to import it. */
const TIMEOUT_MS = 16 * 60_000;

export type DataTable =
	| 'areas'
	| 'goals'
	| 'milestones'
	| 'goalProgressEntries'
	| 'achievements'
	| 'affirmations'
	| 'visionItems'
	| 'wishlistItems'
	| 'tasks'
	| 'taskOccurrences'
	| 'dailyFocus'
	| 'notes'
	| 'inboxItems'
	| 'dailyLogs'
	| 'reviews'
	| 'githubRepos'
	| 'githubCommitDays'
	| 'codingDays'
	| 'codingTimes'
	| 'timelineEvents';

/** Not in DataTable while the import preview has no names for them. */
type CalendarTable = 'calendarEvents' | 'calendarEventOccurrences';

export type DataImportResult = {
	dryRun: boolean;
	counts: Record<DataTable | CalendarTable, number>;
};

/** Where a problem is in data.json. Rows count from 1. Fields that do not apply are absent. */
export type DataImportProblem = {
	table?: string;
	row?: number;
	id?: string;
	field?: string;
	code: string;
};

type ImportProblemDetails = {
	readonly problems: DataImportProblem[];
	/** More problems were found than are listed. */
	readonly hasMore: boolean;
};

export function hasDataImportProblems(
	error: unknown
): error is ApiError & { readonly details: ImportProblemDetails } {
	if (!(error instanceof ApiError) || error.code !== 'invalid_data') return false;
	const { problems, hasMore } = error.details;
	return typeof hasMore === 'boolean' && Array.isArray(problems) && problems.every(isProblem);
}

function isProblem(problem: unknown): problem is DataImportProblem {
	if (problem === null || typeof problem !== 'object') return false;
	const { table, row, id, field, code } = problem as Record<string, unknown>;
	return (
		typeof code === 'string' &&
		[table, id, field].every((text) => text === undefined || typeof text === 'string') &&
		(row === undefined || Number.isInteger(row))
	);
}

/**
 * Restores an export, as the zip or only its data.json, to an account without data.
 * It previews the import unless dryRun is explicitly false. Reload everything after a
 * real import: the language and the time zone can have changed too.
 *
 * Error codes: `account_not_empty`, `import_in_progress`, `file_too_large`,
 * `invalid_file`, `unsupported_format`, and `invalid_data` with a list of problems.
 * `upload_failed`, `server_busy`, and `import_timeout` are worth another try.
 */
export function importData(file: Blob, { dryRun = true, ...options }: ImportDataOptions = {}) {
	return request<DataImportResult>('/import', {
		...options,
		method: 'POST',
		query: { dryRun },
		body: file,
		timeoutMs: TIMEOUT_MS
	});
}

type ImportDataOptions = ApiOptions & { dryRun?: boolean };
