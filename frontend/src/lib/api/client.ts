import type { ServerWake } from './server-wake.svelte';

const TIMEOUT_MS = 10_000;
/** A read that takes this long makes the app look whether the server is asleep. */
const SLOW_MS = 3_000;
const MAX_ATTEMPTS = 3;

/**
 * Names this page until it is loaded again, so that it is not told about its own
 * changes. randomUUID is missing on pages without https.
 */
export const clientId = Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
	byte.toString(16).padStart(2, '0')
).join('');

let writesBlocked = false;
let serverWake: ServerWake | undefined;

/** Lets requests wait for a server that sleeps. Without it, a request is sent as it is. */
export function useServerWake(wake: ServerWake | undefined): void {
	serverWake = wake;
}
let pageOwner: string | undefined;

export function setPageOwner(userId: string | undefined) {
	pageOwner = userId;
}

export function getPageOwner(): string | undefined {
	return pageOwner;
}

/**
 * Refuses every write before it is sent, with the same error as a session that has ended. This
 * page may belong to somebody else than the session the browser has now.
 */
export function blockWrites(blocked: boolean): void {
	writesBlocked = blocked;
}

export type ApiOptions = {
	fetchFn?: typeof fetch;
	signal?: AbortSignal;
};

type RequestOptions = ApiOptions & {
	method?: 'GET' | 'POST' | 'PATCH' | 'PUT';
	/** Sent as JSON, except for a Blob, which is sent as it is. */
	body?: object;
	query?: Record<string, string | number | boolean | undefined>;
	timeoutMs?: number;
	acceptHttpErrors?: boolean;
	ignoreBody?: boolean;
	/** Reads a successful response that is not JSON. */
	read?: (response: Response) => Promise<unknown>;
};

export type ApiErrorKind =
	'http' | 'network' | 'timeout' | 'aborted' | 'invalid_request' | 'invalid_response';

export class ApiError extends Error {
	readonly #details: Readonly<Record<string, unknown>>;

	constructor(
		readonly kind: ApiErrorKind,
		readonly status?: number,
		readonly code?: string,
		details: Record<string, unknown> = {}
	) {
		super(
			kind === 'http' ? `API request failed with status ${status}` : `API request failed (${kind})`
		);
		this.name = 'ApiError';
		this.#details = details;
	}

	get details(): Readonly<Record<string, unknown>> {
		return this.#details;
	}

	get isUnauthenticated(): boolean {
		return this.kind === 'http' && this.status === 401;
	}
}

export function pathSegment(value: string): string {
	// URL parsers normalize dot segments even when percent encoded.
	if (!value || value === '.' || value === '..') throw new ApiError('invalid_request');
	try {
		return encodeURIComponent(value);
	} catch {
		throw new ApiError('invalid_request');
	}
}

export async function request<T>(path: `/${string}`, options: RequestOptions = {}): Promise<T> {
	const query = new URLSearchParams();
	for (const [key, value] of Object.entries(options.query ?? {})) {
		if (value !== undefined) query.set(key, String(value));
	}
	const search = query.size > 0 ? `?${query}` : '';
	const raw = options.body instanceof Blob ? options.body : undefined;
	let body: string | Blob | undefined;
	try {
		body = raw ?? (options.body === undefined ? undefined : JSON.stringify(options.body));
	} catch {
		throw new ApiError('invalid_request');
	}
	const method = options.method ?? 'GET';
	const wake = serverWake;
	// A write is sent once. A server that may be asleep is woken first, so that it is not lost.
	if (method !== 'GET' && !writesBlocked && wake?.mayBeAsleep()) {
		const woke = await wake.wait(options.signal);
		if (options.signal?.aborted) throw new ApiError('aborted');
		if (woke === 'starting') throw new ApiError('http', 503, 'server_starting');
	}

	for (let attempt = 1; ; attempt++) {
		const started = Date.now();
		try {
			return await send<T>(`/api${path}${search}`, method, path, body, raw, options);
		} catch (error) {
			if (!wake || !(error instanceof ApiError)) throw error;
			const sleeping = error.code === 'server_starting';
			// The person decides whether to send a write again.
			if (method !== 'GET') {
				if (sleeping || error.code === 'outcome_unknown') void wake.wait();
				throw error;
			}
			if (attempt === MAX_ATTEMPTS || !(sleeping || error.kind === 'timeout')) throw error;
			const woke = await wake.wait(options.signal);
			if (options.signal?.aborted) throw new ApiError('aborted', error.status);
			// A timeout of an awake server is only that.
			const worthIt = sleeping
				? woke === 'awake' || woke === 'woken'
				: woke === 'woken' || wake.wokenSince(started);
			if (!worthIt) throw error;
		}
	}
}

/** One attempt, with its own timeout. */
async function send<T>(
	url: string,
	method: string,
	path: string,
	body: string | Blob | undefined,
	raw: Blob | undefined,
	options: RequestOptions
): Promise<T> {
	const timeout = AbortSignal.timeout(options.timeoutMs ?? TIMEOUT_MS);
	const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
	const fetchFn = options.fetchFn ?? fetch;
	const signingOut = path === '/auth/logout' || path === '/auth/logout-all';
	if (writesBlocked && method !== 'GET' && !signingOut) {
		throw new ApiError('http', 401, 'session_ended');
	}
	const headers: Record<string, string> = {};
	if (pageOwner) headers['X-Viastra-User'] = pageOwner;
	if (body !== undefined && !raw) headers['Content-Type'] = 'application/json';
	if (method !== 'GET') headers['X-Client-Id'] = clientId;
	let status: number | undefined;

	let slow: ReturnType<typeof setTimeout> | undefined;

	try {
		signal.throwIfAborted();
		const wake = serverWake;
		if (wake && method === 'GET') slow = setTimeout(() => void wake.wait(), SLOW_MS);
		const response = await fetchFn(url, {
			method,
			signal,
			headers,
			body
		});
		status = response.status;
		if (status < 500) serverWake?.answered();
		if (!response.ok && !options.acceptHttpErrors) {
			const data: unknown = options.ignoreBody
				? undefined
				: await response.json().catch(() => {
						// A caller cancellation still takes precedence over an HTTP response.
						if (options.signal?.aborted && signal.reason === options.signal.reason) {
							signal.throwIfAborted();
						}
						return undefined;
					});
			if (status === 401 && response.headers.get('X-Viastra-Session-Changed') === 'true') {
				throw new ApiError('http', status, 'session_changed');
			}
			if (data && typeof data === 'object' && !Array.isArray(data)) {
				const { error, ...details } = data as Record<string, unknown>;
				throw new ApiError('http', status, typeof error === 'string' ? error : undefined, details);
			}
			throw new ApiError('http', status);
		}
		if (status === 204 || options.ignoreBody) return undefined as T;
		return (await (options.read ? options.read(response) : response.json())) as T;
	} catch (error) {
		if (error instanceof ApiError) throw error;
		if (signal.aborted) {
			const kind = timeout.aborted && signal.reason === timeout.reason ? 'timeout' : 'aborted';
			throw new ApiError(kind, status);
		}
		throw new ApiError(
			error instanceof SyntaxError && status !== undefined ? 'invalid_response' : 'network',
			status
		);
	} finally {
		clearTimeout(slow);
	}
}
