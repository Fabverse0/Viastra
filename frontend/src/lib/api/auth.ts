import { error } from '@sveltejs/kit';

export type User = {
	id: string;
	email: string;
	name: string;
	timeZone: string;
	locale: string;
};

const TIMEOUT_MS = 10_000;

/** Returns null when nobody is signed in. Any other failure opens the error page. */
export async function getCurrentUser(fetchFn: typeof fetch = fetch): Promise<User | null> {
	try {
		const response = await fetchFn('/api/me', { signal: AbortSignal.timeout(TIMEOUT_MS) });
		if (response.status === 401) return null;
		if (response.ok) return (await response.json()) as User;
	} catch {
		// Handled below, together with unexpected statuses.
	}
	error(503, 'backend unavailable');
}

/** Rejects when the session may still be active on the server. */
export async function signOut(
	options: { everywhere?: boolean } = {},
	fetchFn: typeof fetch = fetch
): Promise<void> {
	const path = options.everywhere ? '/api/auth/logout-all' : '/api/auth/logout';
	const response = await fetchFn(path, {
		method: 'POST',
		signal: AbortSignal.timeout(TIMEOUT_MS)
	});
	// 401 means the session had already ended.
	if (!response.ok && response.status !== 401) {
		throw new Error(`sign out failed with status ${response.status}`);
	}
}
