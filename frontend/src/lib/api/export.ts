import { ApiError, request, type ApiOptions } from './client';

/** The backend may take 2 minutes to build the archive and 10 to send it. */
const TIMEOUT_MS = 13 * 60_000;

export type DataExport = { blob: Blob; fileName: string };

/**
 * Downloads a zip with everything the user owns, as JSON and Markdown. It rejects
 * when the download is incomplete. Error code `export_in_progress` means that an
 * earlier export of the same user is still running.
 */
export function exportData(options?: ApiOptions) {
	return request<DataExport>('/export', { ...options, timeoutMs: TIMEOUT_MS, read: readArchive });
}

async function readArchive(response: Response): Promise<DataExport> {
	// A page from a proxy or a login portal must not be saved as if it were the archive.
	if (response.headers.get('Content-Type') !== 'application/zip') {
		throw new ApiError('invalid_response', response.status);
	}
	const disposition = response.headers.get('Content-Disposition') ?? '';
	const fileName = /filename="([\w.-]+)"/.exec(disposition)?.[1] ?? 'viastra-export.zip';
	return { blob: await response.blob(), fileName };
}
