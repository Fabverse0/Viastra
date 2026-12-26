// Pure rules of the service worker, kept apart so they can be tested without one.

export function isApiPath(pathname: string) {
	return pathname === '/api' || pathname.startsWith('/api/');
}

/** Cloudflare reads _headers itself, and redirects an address that ends in .html. */
export function isHostingFile(pathname: string) {
	return pathname.endsWith('/_headers') || pathname.endsWith('/404.html');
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

/**
 * True when every build file the shell asks for is one of this build's. The shell is the only
 * precached file without a hash in its name, so during a deploy it can come from another release.
 */
export function shellMatchesBuild(
	html: string,
	shellPath: string,
	buildFiles: ReadonlySet<string>
) {
	const references = [...html.matchAll(/["']([^"']*_app\/immutable\/[^"']*)["']/g)];
	// Resolved against the shell's address, because vite preview renders relative references.
	const base = new URL(shellPath, 'http://shell.invalid');
	return (
		// A page that asks for nothing, such as a maintenance page, is not the shell.
		references.length > 0 &&
		references.every(([, reference]) => buildFiles.has(new URL(reference, base).pathname))
	);
}
