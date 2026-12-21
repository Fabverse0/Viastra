import { error } from '@sveltejs/kit';
import { ApiError, request } from './client';

export type User = {
	id: string;
	email: string;
	name: string;
	timeZone: string;
	locale: string;
};

export const googleLoginPath = '/api/auth/google/login';

/** Returns null when nobody is signed in. Any other failure opens the error page. */
export async function getCurrentUser(fetchFn: typeof fetch = fetch): Promise<User | null> {
	try {
		const user = await request<User | null | undefined>('/me', { fetchFn });
		if (user !== undefined) return user;
	} catch (err) {
		if (err instanceof ApiError && err.isUnauthenticated) return null;
	}
	error(503, 'backend unavailable');
}

/** Rejects when the session may still be active on the server. */
export async function signOut(
	options: { everywhere?: boolean } = {},
	fetchFn: typeof fetch = fetch
): Promise<void> {
	const path = options.everywhere ? '/auth/logout-all' : '/auth/logout';
	try {
		await request<void>(path, { method: 'POST', fetchFn, ignoreBody: true });
	} catch (err) {
		if (err instanceof ApiError) {
			if (err.isUnauthenticated) return;
			if (err.kind === 'http') {
				throw new Error(`sign out failed with status ${err.status}`, { cause: err });
			}
		}
		throw err;
	}
}
