// Pure rules of the service worker, kept apart so they can be tested without one.

export function isApiPath(pathname: string) {
	return pathname === '/api' || pathname.startsWith('/api/');
}

/** A redirect or an error page must never be stored under the address that was asked for. */
export async function fetchForCache(
	path: string,
	init: RequestInit,
	fetchFn: typeof fetch = fetch
) {
	const response = await fetchFn(path, { ...init, redirect: 'error' });
	if (!response.ok) throw new Error(`cannot precache ${path}: status ${response.status}`);
	return response;
}
