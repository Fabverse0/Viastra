import { ApiError } from '#lib/api/client.js';

/**
 * Turns true when the server no longer knows the session. The page stays as it is, because it
 * may hold text that is not saved yet.
 */
export const session = $state({ ended: false });

export function noteSignedOut(error: unknown) {
	if (error instanceof ApiError && error.isUnauthenticated) session.ended = true;
}
