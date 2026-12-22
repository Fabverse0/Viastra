import { describe, expect, it, vi } from 'vitest';
import { getCurrentUser, patchCurrentUser, signOut } from './auth';

const respond = (status: number, body: string | null = null) =>
	vi.fn<typeof fetch>(() => Promise.resolve(new Response(body, { status })));

describe('getCurrentUser', () => {
	it('returns the signed-in user', async () => {
		const user = { id: '1', email: 'me@example.com', name: 'Me', timeZone: 'UTC', locale: 'id' };
		expect(await getCurrentUser(respond(200, JSON.stringify(user)))).toEqual(user);
	});

	it('returns null when nobody is signed in', async () => {
		expect(await getCurrentUser(respond(401, '{"error":"unauthenticated"}'))).toBeNull();
	});

	it('returns null when a 401 body times out', async () => {
		const timeout = new AbortController();
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timeout.signal);
		const response = new Response(null, { status: 401 });
		vi.spyOn(response, 'json').mockImplementation(() => {
			timeout.abort();
			return Promise.reject(new Error('Reading the body timed out'));
		});
		try {
			await expect(getCurrentUser(() => Promise.resolve(response))).resolves.toBeNull();
		} finally {
			timeoutFn.mockRestore();
		}
	});

	// Treating an outage as "signed out" would send people to the login page for no reason.
	it.each([
		['the backend fails', respond(500)],
		['the backend sends no content', respond(204)],
		['the body is not JSON', respond(200, '<html></html>')],
		['the request fails', () => Promise.reject(new TypeError('network error'))]
	])('raises 503 when %s', async (_, fetchFn) => {
		await expect(getCurrentUser(fetchFn)).rejects.toMatchObject({ status: 503 });
	});
});

describe('patchCurrentUser', () => {
	it('sends only the supplied fields and returns the user', async () => {
		const user = { id: '1', email: 'me@example.com', name: 'Me', timeZone: 'UTC', locale: 'en' };
		const fetchFn = respond(200, JSON.stringify(user));
		await expect(patchCurrentUser({ locale: 'en' }, { fetchFn })).resolves.toEqual(user);
		expect(fetchFn).toHaveBeenCalledWith(
			'/api/me',
			expect.objectContaining({ method: 'PATCH', body: '{"locale":"en"}' })
		);
	});

	it('reports why the server refused a value', async () => {
		const fetchFn = respond(422, '{"error":"invalid_time_zone"}');
		await expect(patchCurrentUser({ timeZone: 'Local' }, { fetchFn })).rejects.toMatchObject({
			status: 422,
			code: 'invalid_time_zone'
		});
	});
});

describe('signOut', () => {
	it.each([
		[{}, '/api/auth/logout'],
		[{ everywhere: true }, '/api/auth/logout-all']
	])('posts %o to %s', async (options, path) => {
		const fetchFn = respond(204);
		await signOut(options, fetchFn);
		expect(fetchFn).toHaveBeenCalledWith(path, expect.objectContaining({ method: 'POST' }));
	});

	it('accepts a session that had already ended', async () => {
		await expect(signOut({}, respond(401))).resolves.toBeUndefined();
	});

	it('rejects when the server fails', async () => {
		await expect(signOut({}, respond(500))).rejects.toThrow('500');
	});

	it('rejects when the network fails', async () => {
		const fetchFn = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('Network failure'));
		await expect(signOut({}, fetchFn)).rejects.toMatchObject({ kind: 'network' });
	});

	it('rejects when the request times out', async () => {
		const timeout = new AbortController();
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timeout.signal);
		const fetchFn: typeof fetch = (_url, init) => {
			timeout.abort();
			init?.signal?.throwIfAborted();
			return Promise.reject(new Error('Missing timeout signal'));
		};
		try {
			await expect(signOut({}, fetchFn)).rejects.toMatchObject({ kind: 'timeout' });
		} finally {
			timeoutFn.mockRestore();
		}
	});
});
