import type { User } from '#lib/api/auth.js';
import { ApiError, request } from '#lib/api/client.js';

/**
 * Turns true when the server no longer knows the session. The page stays as it is, because it
 * may hold text that is not saved yet.
 */
export const session = $state({ ended: false });

export function noteSignedOut(error: unknown) {
	if (error instanceof ApiError && error.isUnauthenticated) session.ended = true;
}

/**
 * Continues the session when the same person signed in elsewhere, for example in another tab, and
 * comes back to this page. Returns a function that stops it.
 */
export function watchSignIn(
	userId: string,
	options: {
		fetchFn?: typeof fetch;
		page?: Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>;
	} = {}
): () => void {
	const { fetchFn, page = document } = options;
	const stopped = new AbortController();

	async function check() {
		if (page.visibilityState !== 'visible') return;
		try {
			const user = await request<User>('/me', { fetchFn, signal: stopped.signal });
			if (user.id === userId) session.ended = false;
		} catch {
			// Still signed out, or no connection. The message stays until the next visit.
		}
	}

	const comeBack = () => void check();
	page.addEventListener('visibilitychange', comeBack);
	return () => {
		stopped.abort();
		page.removeEventListener('visibilitychange', comeBack);
	};
}
