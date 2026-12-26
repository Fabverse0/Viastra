import { describe, expect, it, vi } from 'vitest';
import { proxy } from './proxy';

const BACKEND = 'https://backend.example';
const SITE = 'https://viastra.example';

/** An answer of the backend itself, which always carries a request ID. */
const fromApp = (status: number, init: { body?: string; headers?: HeadersInit } = {}) => {
	const headers = new Headers(init.headers);
	headers.set('X-Request-Id', 'abc');
	return new Response(init.body ?? null, { status, headers });
};

const answering = (response: Response) => vi.fn<typeof fetch>(() => Promise.resolve(response));

function sent(fetchFn: ReturnType<typeof answering>) {
	const [input, init] = fetchFn.mock.calls[0] ?? [];
	return { request: input as Request, init };
}

describe('proxy', () => {
	it('passes method, path, query, headers and body on, without following or caching', async () => {
		const fetchFn = answering(fromApp(201));
		const request = new Request(`${SITE}/api/tasks?date=2027-01-01&q=a%20b`, {
			method: 'POST',
			headers: { Cookie: 'a=1', 'X-Client-Id': 'page', 'Content-Type': 'application/json' },
			body: '{"title":"x"}'
		});

		await proxy(request, BACKEND, fetchFn);

		const { request: forwarded, init } = sent(fetchFn);
		expect(forwarded.url).toBe(`${BACKEND}/api/tasks?date=2027-01-01&q=a%20b`);
		expect(forwarded.method).toBe('POST');
		expect(forwarded.headers.get('Cookie')).toBe('a=1');
		expect(forwarded.headers.get('X-Client-Id')).toBe('page');
		expect(await forwarded.text()).toBe('{"title":"x"}');
		expect(init).toMatchObject({ redirect: 'manual', cache: 'no-store' });
	});

	it.each([
		'//evil.example/api/me',
		'/\\evil.example/api/me',
		'/api/..%2f..%2f@evil.example',
		'/api/me?next=https://evil.example'
	])('never lets the caller choose the host with %s', async (path) => {
		const fetchFn = answering(fromApp(200));
		await proxy(new Request(SITE + path), BACKEND, fetchFn);
		const { request } = sent(fetchFn);
		expect(new URL(request.url).host).toBe('backend.example');
	});

	it('returns the backend answer itself, so streams, cookies and redirects stay as they are', async () => {
		const headers = new Headers({ Location: 'https://accounts.google.example/' });
		headers.append('Set-Cookie', 'a=1; Path=/');
		headers.append('Set-Cookie', 'b=2; Path=/');
		const answer = fromApp(303, { headers });

		const got = await proxy(
			new Request(`${SITE}/api/auth/google/login`),
			BACKEND,
			answering(answer)
		);

		expect(got).toBe(answer);
		expect(got.headers.getSetCookie()).toEqual(['a=1; Path=/', 'b=2; Path=/']);
	});

	it.each([
		['a refusal of its own', fromApp(503, { body: '{"error":"import_timeout"}' })],
		['a plain 404', fromApp(404, { body: '404 page not found' })],
		['a crash', fromApp(500)]
	])('keeps %s of the backend', async (_, answer) => {
		await expect(proxy(new Request(`${SITE}/api/x`), BACKEND, answering(answer))).resolves.toBe(
			answer
		);
	});

	it.each([
		[
			'the waking page',
			new Response('<html>loading</html>', {
				status: 200,
				headers: { 'Content-Type': 'text/html; charset=utf-8' }
			})
		],
		['a bad gateway', new Response('bad gateway', { status: 502 })],
		['an unavailable service', new Response('<html></html>', { status: 503 })],
		['a gateway timeout', new Response(null, { status: 504 })],
		[
			'a missing server',
			new Response('{"code":404}', {
				status: 404,
				headers: { 'Content-Type': 'application/json', 'X-Railway-Fallback': 'true' }
			})
		]
	])('reports %s as a server that is starting', async (_, answer) => {
		const got = await proxy(new Request(`${SITE}/api/me`), BACKEND, answering(answer));

		expect(got.status).toBe(503);
		expect(got.headers.get('Content-Type')).toBe('application/json');
		expect(got.headers.get('Cache-Control')).toBe('no-store');
		await expect(got.json()).resolves.toEqual({ error: 'server_starting' });
	});

	it.each([
		['a lost connection', () => Promise.reject(new Error('reset'))],
		['a bad gateway', () => Promise.resolve(new Response('bad gateway', { status: 502 }))],
		['a gateway timeout', () => Promise.resolve(new Response(null, { status: 504 }))]
	])('does not promise that a write was lost after %s', async (_, answer) => {
		const request = () => new Request(`${SITE}/api/tasks`, { method: 'POST', body: '{}' });
		const got = await proxy(request(), BACKEND, vi.fn<typeof fetch>(answer));

		expect(got.status).toBe(502);
		await expect(got.json()).resolves.toEqual({ error: 'outcome_unknown' });
	});

	it('knows that a write did not reach a server that is starting', async () => {
		const request = new Request(`${SITE}/api/tasks`, { method: 'POST', body: '{}' });
		const got = await proxy(request, BACKEND, answering(new Response('', { status: 503 })));
		await expect(got.json()).resolves.toEqual({ error: 'server_starting' });
	});

	it('does not say where the backend is when it cannot be reached', async () => {
		const fetchFn = vi.fn<typeof fetch>(() =>
			Promise.reject(new Error(`connect ECONNREFUSED ${BACKEND}`))
		);

		const got = await proxy(new Request(`${SITE}/api/me`), BACKEND, fetchFn);

		expect(got.status).toBe(503);
		const everything = (await got.text()) + JSON.stringify([...got.headers]);
		expect(everything).toContain('server_starting');
		expect(everything).not.toContain('backend.example');
	});

	it.each([undefined, '', 'not a url', 'http://backend.example', 'ftp://backend.example'])(
		'refuses to pass anything on to BACKEND_URL %j',
		async (backend) => {
			const fetchFn = answering(fromApp(200));
			const got = await proxy(new Request(`${SITE}/api/me`), backend, fetchFn);

			expect(got.status).toBe(500);
			await expect(got.json()).resolves.toEqual({ error: 'proxy_not_configured' });
			expect(fetchFn).not.toHaveBeenCalled();
		}
	);

	it('allows plain http for a backend on the same machine', async () => {
		const fetchFn = answering(fromApp(200));
		await proxy(new Request(`${SITE}/api/me`), 'http://127.0.0.1:8095', fetchFn);
		const { request } = sent(fetchFn);
		expect(request.url).toBe('http://127.0.0.1:8095/api/me');
	});
});
