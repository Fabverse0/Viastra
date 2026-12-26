import { describe, expect, it, vi } from 'vitest';
import { fetchForCache, isApiPath, isHostingFile, shellMatchesBuild } from './rules.js';

describe('isApiPath', () => {
	it.each(['/api', '/api/', '/api/me', '/api/events', '/api/auth/google/login'])(
		'matches %s',
		(path) => {
			expect(isApiPath(path)).toBe(true);
		}
	);

	it.each(['/', '/apis', '/api-docs.png', '/_app/immutable/chunks/api.js'])(
		'leaves %s alone',
		(path) => {
			expect(isApiPath(path)).toBe(false);
		}
	);
});

describe('isHostingFile', () => {
	// The hosting reads or redirects these, so asking for them would make the install fail.
	it.each(['/_headers', '/_app/404.html'])('matches %s', (path) => {
		expect(isHostingFile(path)).toBe(true);
	});

	it.each(['/', '/manifest.webmanifest', '/icon-192.png', '/_app/immutable/chunks/a.js'])(
		'leaves %s alone',
		(path) => {
			expect(isHostingFile(path)).toBe(false);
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

describe('shellMatchesBuild', () => {
	const build = new Set(['/_app/immutable/entry/start.aaa.js', '/_app/immutable/assets/0.bbb.css']);
	// The shape of the fallback page that adapter-static writes.
	const shell = (...paths: string[]) =>
		paths.map((path) => `<link href="${path}" rel="modulepreload">`).join('\n') +
		`<script>import("${paths[0]}");</script>`;

	it('accepts a shell that only asks for files of this build', () => {
		expect(shellMatchesBuild(shell(...build), '/', build)).toBe(true);
	});

	it('refuses a shell of another release', () => {
		const html = shell('/_app/immutable/entry/start.zzz.js', '/_app/immutable/assets/0.bbb.css');
		expect(shellMatchesBuild(html, '/', build)).toBe(false);
	});

	it('refuses a shell when only the inline import is from another release', () => {
		const html = shell(...build) + "<script>import('/_app/immutable/entry/app.zzz.js')</script>";
		expect(shellMatchesBuild(html, '/', build)).toBe(false);
	});

	it('refuses a page that asks for no build file, such as a maintenance page', () => {
		expect(shellMatchesBuild('<h1>Back soon</h1>', '/', build)).toBe(false);
	});

	it('resolves the relative references that vite preview renders', () => {
		const html = shell('./_app/immutable/entry/start.aaa.js');
		expect(shellMatchesBuild(html, '/', build)).toBe(true);
	});
});
