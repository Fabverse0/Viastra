import { describe, expect, it, vi } from 'vitest';
import { getCurrentUser, signOut } from './auth';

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

	// Treating an outage as "signed out" would send people to the login page for no reason.
	it.each([
		['the backend fails', respond(500)],
		['the body is not JSON', respond(200, '<html></html>')],
		['the request fails', () => Promise.reject(new TypeError('network error'))]
	])('raises 503 when %s', async (_, fetchFn) => {
		await expect(getCurrentUser(fetchFn)).rejects.toMatchObject({ status: 503 });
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
});
