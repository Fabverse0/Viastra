import { describe, expect, it, vi } from 'vitest';
import { fetchForCache, isApiPath } from './rules.js';

describe('isApiPath', () => {
	it.each(['/api', '/api/', '/api/me', '/api/auth/google/login'])('matches %s', (path) => {
		expect(isApiPath(path)).toBe(true);
	});

	it.each(['/', '/apis', '/api-docs.png', '/_app/immutable/chunks/api.js'])(
		'leaves %s alone',
		(path) => {
			expect(isApiPath(path)).toBe(false);
		}
	);
});

describe('fetchForCache', () => {
	it('refuses to follow redirects', async () => {
		const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response('ok'));
		await fetchForCache('/', { cache: 'reload' }, fetchFn);
		expect(fetchFn).toHaveBeenCalledWith('/', { cache: 'reload', redirect: 'error' });
	});

	it.each([404, 500])('rejects a %s response', async (status) => {
		const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response('', { status }));
		await expect(fetchForCache('/', {}, fetchFn)).rejects.toThrow(String(status));
	});
});
