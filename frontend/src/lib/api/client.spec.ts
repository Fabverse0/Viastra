import { describe, expect, it, vi } from 'vitest';
import { ApiError, pathSegment, request } from './client';

const respond = (status: number, body: string | null) =>
	vi.fn<typeof fetch>(() => Promise.resolve(new Response(body, { status })));

describe('request', () => {
	it('sends JSON with a relative URL and returns the parsed response', async () => {
		const fetchFn = respond(201, '{"id":"example"}');
		const body = { title: 'Read', dueDate: null };
		await expect(request('/tasks', { fetchFn, method: 'POST', body })).resolves.toEqual({
			id: 'example'
		});
		expect(fetchFn).toHaveBeenCalledWith(
			'/api/tasks',
			expect.objectContaining({
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(body)
			})
		);
		expect(fetchFn.mock.calls[0]?.[1]?.signal).toBeInstanceOf(AbortSignal);
	});

	it('does not attempt to parse a 204 response', async () => {
		await expect(request('/areas/order', { fetchFn: respond(204, null) })).resolves.toBeUndefined();
	});

	it('omits Content-Type when the request has no body', async () => {
		const fetchFn = respond(200, '{}');
		await request('/tasks', { fetchFn });
		expect(new Headers(fetchFn.mock.calls[0]?.[1]?.headers).has('Content-Type')).toBe(false);
	});

	it('keeps the backend code and details out of the error message', async () => {
		const problems = [{ line: 3, code: 'invalid_title' }];
		const fetchFn = respond(
			422,
			JSON.stringify({ error: 'invalid_document', problems, input: 'Private note' })
		);
		const result = request('/goals/import', { fetchFn });
		await expect(result).rejects.toBeInstanceOf(ApiError);
		await expect(result).rejects.toMatchObject({
			kind: 'http',
			status: 422,
			code: 'invalid_document',
			details: { problems, input: 'Private note' },
			message: 'API request failed with status 422',
			isUnauthenticated: false
		});
	});

	it('preserves HTTP status for a non-JSON error response', async () => {
		await expect(
			request('/tasks', { fetchFn: respond(502, '<html>gateway</html>') })
		).rejects.toMatchObject({
			kind: 'http',
			status: 502,
			code: undefined,
			details: {},
			message: 'API request failed with status 502'
		});
	});

	it('flags 401 even when there is no error code', async () => {
		await expect(request('/tasks', { fetchFn: respond(401, null) })).rejects.toMatchObject({
			status: 401,
			isUnauthenticated: true
		});
	});

	it('reports malformed success JSON without including parser output', async () => {
		await expect(
			request('/notes', { fetchFn: respond(200, 'Private note') })
		).rejects.toMatchObject({
			kind: 'invalid_response',
			status: 200,
			message: 'API request failed (invalid_response)'
		});
	});

	it('reports network failure without including the cause', async () => {
		const fetchFn = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('private URL'));
		const result = request('/notes', { fetchFn });
		await expect(result).rejects.toMatchObject({
			kind: 'network',
			status: undefined,
			message: 'API request failed (network)'
		});
		await expect(result).rejects.not.toHaveProperty('cause');
	});

	it('enforces the default ten-second timeout even with a caller signal', async () => {
		const timeout = new AbortController();
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timeout.signal);
		const caller = new AbortController();
		try {
			const fetchFn: typeof fetch = (_url, init) => {
				timeout.abort(new DOMException('Timed out', 'TimeoutError'));
				init?.signal?.throwIfAborted();
				return Promise.reject(new Error('Missing timeout signal'));
			};
			await expect(request('/notes', { fetchFn, signal: caller.signal })).rejects.toMatchObject({
				kind: 'timeout'
			});
			expect(timeoutFn).toHaveBeenCalledWith(10_000);
		} finally {
			timeoutFn.mockRestore();
		}
	});

	it('distinguishes caller cancellation from timeout', async () => {
		const caller = new AbortController();
		const fetchFn: typeof fetch = (_url, init) => {
			caller.abort(new DOMException('Caller deadline', 'TimeoutError'));
			init?.signal?.throwIfAborted();
			return Promise.reject(new Error('Missing caller signal'));
		};
		await expect(request('/tasks', { fetchFn, signal: caller.signal })).rejects.toMatchObject({
			kind: 'aborted',
			message: 'API request failed (aborted)'
		});
	});

	it('does not call fetch when the caller signal is already aborted', async () => {
		const caller = new AbortController();
		const fetchFn = respond(200, '{}');
		caller.abort();
		await expect(request('/tasks', { fetchFn, signal: caller.signal })).rejects.toMatchObject({
			kind: 'aborted'
		});
		expect(fetchFn).not.toHaveBeenCalled();
	});

	it.each([
		{ status: 200, kind: 'timeout' },
		{ status: 401, kind: 'http' }
	])('preserves status $status when reading the body times out', async ({ status, kind }) => {
		const timeout = new AbortController();
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timeout.signal);
		const response = new Response(null, { status });
		vi.spyOn(response, 'json').mockImplementation(() => {
			timeout.abort();
			return Promise.reject(new Error('Reading the body timed out'));
		});
		try {
			await expect(
				request('/tasks', { fetchFn: () => Promise.resolve(response) })
			).rejects.toMatchObject({
				kind,
				status,
				isUnauthenticated: status === 401
			});
		} finally {
			timeoutFn.mockRestore();
		}
	});

	it('preserves HTTP status when reading the error body fails', async () => {
		const response = new Response(null, { status: 503 });
		vi.spyOn(response, 'json').mockRejectedValue(new TypeError('Body disconnected'));
		await expect(
			request('/tasks', { fetchFn: () => Promise.resolve(response) })
		).rejects.toMatchObject({
			kind: 'http',
			status: 503
		});
	});

	it('preserves caller cancellation and status when reading an error body', async () => {
		const caller = new AbortController();
		const response = new Response(null, { status: 401 });
		vi.spyOn(response, 'json').mockImplementation(() => {
			caller.abort();
			return Promise.reject(new Error('Body canceled'));
		});
		await expect(
			request('/tasks', {
				fetchFn: () => Promise.resolve(response),
				signal: caller.signal
			})
		).rejects.toMatchObject({ kind: 'aborted', status: 401, isUnauthenticated: false });
	});

	it('rejects an unserializable body without calling fetch', async () => {
		const body: { self?: object } = {};
		body.self = body;
		const fetchFn = respond(200, '{}');
		const result = request('/tasks', { method: 'POST', body, fetchFn });
		await expect(result).rejects.toBeInstanceOf(ApiError);
		await expect(result).rejects.toMatchObject({ kind: 'invalid_request' });
		expect(fetchFn).not.toHaveBeenCalled();
	});

	it.each(['', '.', '..'])('rejects invalid path segment %j', (segment) => {
		expect(() => pathSegment(segment)).toThrow(ApiError);
		expect(() => pathSegment(segment)).toThrow('API request failed (invalid_request)');
	});
});
