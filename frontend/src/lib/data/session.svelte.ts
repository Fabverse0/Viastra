import type { User } from '#lib/api/auth.js';
import { ApiError, blockWrites, request } from '#lib/api/client.js';

class Session {
	#ended = $state(false);
	accountChanged = $state(false);

	/**
	 * True when the server no longer knows the session, or knows it as somebody else's. The page
	 * stays as it is, because it may hold text that is not saved yet, but it cannot save any more.
	 */
	get ended(): boolean {
		return this.#ended;
	}

	set ended(ended: boolean) {
		this.#ended = ended;
		blockWrites(ended);
	}
}

export const session = new Session();

export function noteSignedOut(error: unknown) {
	if (error instanceof ApiError && error.isUnauthenticated) {
		if (error.code === 'session_changed') session.accountChanged = true;
		session.ended = true;
	}
}

/**
 * Compares who is signed in with the person this page was opened for, whenever someone comes back
 * to it. Another tab may have signed out, or signed in as somebody else. Returns a function that
 * stops it.
 */
export function watchUser(
	userId: string,
	options: {
		fetchFn?: typeof fetch;
		page?: Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>;
		focus?: Pick<Window, 'addEventListener' | 'removeEventListener'>;
	} = {}
): () => void {
	const { fetchFn, page = document, focus = window } = options;
	const stopped = new AbortController();
	let checking = false;

	async function check() {
		if (checking || page.visibilityState !== 'visible') return;
		checking = true;
		try {
			const user = await request<User>('/me', { fetchFn, signal: stopped.signal });
			if (stopped.signal.aborted) return;
			session.accountChanged = session.ended = user.id !== userId;
		} catch (error) {
			// Without a connection nothing is known, so nothing changes until the next visit.
			noteSignedOut(error);
		} finally {
			checking = false;
		}
	}

	const comeBack = () => void check();
	page.addEventListener('visibilitychange', comeBack);
	// Two windows beside each other are both visible all the time.
	focus.addEventListener('focus', comeBack);
	return () => {
		stopped.abort();
		page.removeEventListener('visibilitychange', comeBack);
		focus.removeEventListener('focus', comeBack);
	};
}
