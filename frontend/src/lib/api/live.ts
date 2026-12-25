import { ApiError, clientId, getPageOwner, request } from './client';

/** Waits between attempts when the browser has given up on a connection. */
const RETRY_MS = 5_000;
const MAX_RETRY_MS = 5 * 60_000;

export type LiveOptions = {
	/**
	 * Any data may have changed, so load what is on screen again. Also called after
	 * every connection, the first included, because changes before it were missed.
	 */
	onChange: () => void;
	/** The session has ended. Nothing is called after this. */
	onSignedOut?: (error: ApiError) => void;
	fetchFn?: typeof fetch;
	createSource?: (url: string) => EventSource;
	page?: Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>;
};

/**
 * Listens for changes made on other devices and in other tabs, but not for those
 * of this page. It is only connected while the page is visible. Returns a function
 * that stops it.
 */
export function connectLive(options: LiveOptions): () => void {
	const { onChange, onSignedOut, fetchFn, page = document } = options;
	const createSource = options.createSource ?? ((url) => new EventSource(url));
	let connection: AbortController | undefined;
	let failures = 0;

	function connect() {
		const { signal } = (connection = new AbortController());
		const query = new URLSearchParams({ client: clientId });
		const owner = getPageOwner();
		if (owner) query.set('user', owner);
		const source = createSource(`/api/events?${query}`);
		signal.addEventListener('abort', () => source.close());
		source.addEventListener('changed', () => {
			failures = 0;
			onChange();
		});
		source.addEventListener('error', () => {
			// In any other state the browser is already connecting again by itself.
			if (source.readyState === source.CLOSED) void recover(signal);
		});
	}

	async function recover(signal: AbortSignal) {
		// EventSource hides the status of a refused connection, so ask another endpoint.
		const signedOut = await hasSignedOut(signal, fetchFn);
		if (signal.aborted) return;
		if (signedOut) {
			stop();
			onSignedOut?.(signedOut);
			return;
		}
		const timer = setTimeout(connect, Math.min(RETRY_MS * 2 ** failures++, MAX_RETRY_MS));
		signal.addEventListener('abort', () => clearTimeout(timer));
	}

	function followVisibility() {
		connection?.abort();
		if (page.visibilityState === 'visible') connect();
	}

	function stop() {
		page.removeEventListener('visibilitychange', followVisibility);
		connection?.abort();
	}

	page.addEventListener('visibilitychange', followVisibility);
	followVisibility();
	return stop;
}

async function hasSignedOut(signal: AbortSignal, fetchFn?: typeof fetch) {
	try {
		await request('/me', { signal, fetchFn });
		return undefined;
	} catch (error) {
		return error instanceof ApiError && error.isUnauthenticated ? error : undefined;
	}
}
