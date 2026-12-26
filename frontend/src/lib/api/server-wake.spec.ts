import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { request, useServerWake } from './client';
import { ServerWake } from './server-wake.svelte';

const MINUTE = 60_000;

const json = (status: number, body: object) => new Response(JSON.stringify(body), { status });
const up = () => Promise.resolve(json(200, { status: 'ok' }));
const starting = () => Promise.resolve(json(503, { error: 'server_starting' }));
/** A request that the hosting holds on to while the server wakes. */
const held = (_url: unknown, init?: RequestInit) =>
	new Promise<Response>((_, reject) => {
		init?.signal?.addEventListener('abort', () => reject(new DOMException('', 'AbortError')));
	});

/** Answers each call with the next behaviour, and then keeps the last one. */
function server(...answers: ((url: unknown, init?: RequestInit) => Promise<Response>)[]) {
	let call = 0;
	return vi.fn<typeof fetch>((url, init) =>
		answers[Math.min(call++, answers.length - 1)](url, init)
	);
}

const urls = (fetchFn: ReturnType<typeof server>) => fetchFn.mock.calls.map(([url]) => url);

beforeEach(() => void vi.useFakeTimers());
afterEach(() => {
	useServerWake(undefined);
	vi.useRealTimers();
});

describe('ServerWake', () => {
	it('says nothing about a server that answers at once', async () => {
		const wake = new ServerWake(server(up));
		await expect(wake.wait()).resolves.toBe('awake');
		expect(wake.waking).toBe(false);
	});

	it('keeps asking while the server is starting, and says so meanwhile', async () => {
		const probe = server(starting, starting, up);
		const wake = new ServerWake(probe);
		const done = wake.wait();
		await vi.advanceTimersByTimeAsync(0);
		expect(wake.waking).toBe(true);
		await vi.advanceTimersByTimeAsync(10_000);
		await expect(done).resolves.toBe('woken');
		expect(wake.waking).toBe(false);
		expect(probe).toHaveBeenCalledTimes(3);
		expect(urls(probe)[0]).toBe('/api/live');
	});

	it('takes a held request for a server that is waking', async () => {
		const wake = new ServerWake(server(held, up));
		const done = wake.wait();
		await vi.advanceTimersByTimeAsync(5_000);
		expect(wake.waking).toBe(true);
		await vi.advanceTimersByTimeAsync(30_000);
		await expect(done).resolves.toBe('woken');
	});

	it('asks once for everybody who waits', async () => {
		const probe = server(starting, up);
		const wake = new ServerWake(probe);
		const both = Promise.all([wake.wait(), wake.wait()]);
		await vi.advanceTimersByTimeAsync(10_000);
		await expect(both).resolves.toEqual(['woken', 'woken']);
		expect(probe).toHaveBeenCalledTimes(2);
	});

	it('does not take a missing connection for a sleeping server', async () => {
		const wake = new ServerWake(server(() => Promise.reject(new TypeError('offline'))));
		await expect(wake.wait()).resolves.toBe('unreachable');
		expect(wake.waking).toBe(false);
	});

	it('gives up after a few minutes', async () => {
		const wake = new ServerWake(server(starting));
		const done = wake.wait();
		await vi.advanceTimersByTimeAsync(4 * MINUTE);
		await expect(done).resolves.toBe('starting');
		expect(wake.waking).toBe(false);
	});

	it('asks again when the page was frozen while it waited', async () => {
		const wake = new ServerWake(server(held, up));
		const done = wake.wait();
		// The clock goes on while the timers of a frozen page stand still.
		await vi.advanceTimersByTimeAsync(1_000);
		vi.setSystemTime(Date.now() + 10 * MINUTE);
		await vi.advanceTimersByTimeAsync(30_000);
		await expect(done).resolves.toBe('woken');
	});

	it('expects a server to be asleep after a quarter of an hour of silence', async () => {
		const wake = new ServerWake(server(up));
		expect(wake.mayBeAsleep()).toBe(false);
		wake.answered();
		await vi.advanceTimersByTimeAsync(13 * MINUTE);
		expect(wake.mayBeAsleep()).toBe(false);
		await vi.advanceTimersByTimeAsync(2 * MINUTE);
		expect(wake.mayBeAsleep()).toBe(true);
	});
});

describe('request with a server that sleeps', () => {
	const install = (probe: ReturnType<typeof server>) => {
		const wake = new ServerWake(probe);
		useServerWake(wake);
		return wake;
	};

	it('repeats a read until the server is up', async () => {
		install(server(starting, up));
		const fetchFn = server(starting, () => Promise.resolve(json(200, { id: 'a' })));
		const got = request('/tasks', { fetchFn });
		await vi.advanceTimersByTimeAsync(10_000);
		await expect(got).resolves.toEqual({ id: 'a' });
		expect(fetchFn).toHaveBeenCalledTimes(2);
	});

	it('never repeats a write by itself', async () => {
		const probe = server(starting, up);
		const wake = install(probe);
		const fetchFn = server(starting);
		await expect(
			request('/tasks', { fetchFn, method: 'POST', body: { title: 'x' } })
		).rejects.toMatchObject({ status: 503, code: 'server_starting' });
		// The app looks for the server by now, and says what it finds.
		await vi.advanceTimersByTimeAsync(0);
		expect(wake.waking).toBe(true);
		await vi.advanceTimersByTimeAsync(MINUTE);
		expect(fetchFn).toHaveBeenCalledTimes(1);
	});

	it('wakes a server that may be asleep before it sends a write, once', async () => {
		const probe = server(starting, starting, up);
		const wake = install(probe);
		wake.answered();
		await vi.advanceTimersByTimeAsync(20 * MINUTE);
		const fetchFn = server(() => Promise.resolve(json(201, { id: 'a' })));

		const got = request('/tasks', { fetchFn, method: 'POST', body: { title: 'x' } });
		await vi.advanceTimersByTimeAsync(2_000);
		expect(fetchFn).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(10_000);

		await expect(got).resolves.toEqual({ id: 'a' });
		expect(fetchFn).toHaveBeenCalledTimes(1);
	});

	it('does not send a write to a server that did not come up', async () => {
		const wake = install(server(starting));
		wake.answered();
		await vi.advanceTimersByTimeAsync(20 * MINUTE);
		const fetchFn = server(up);

		const got = expect(request('/tasks', { fetchFn, method: 'POST' })).rejects.toMatchObject({
			code: 'server_starting'
		});
		await vi.advanceTimersByTimeAsync(4 * MINUTE);

		await got;
		expect(fetchFn).not.toHaveBeenCalled();
	});

	it('stops waiting when the caller does', async () => {
		install(server(starting));
		const caller = new AbortController();
		const fetchFn = server(starting);
		const got = expect(request('/tasks', { fetchFn, signal: caller.signal })).rejects.toMatchObject(
			{ kind: 'aborted' }
		);
		await vi.advanceTimersByTimeAsync(1_000);
		caller.abort();
		await got;
		expect(fetchFn).toHaveBeenCalledTimes(1);
	});

	it('repeats a read that ran out of time while the server was waking', async () => {
		// The timeout of a request is not one of the faked timers.
		vi.useRealTimers();
		const wake = install(server(starting, up));
		vi.spyOn(wake, 'wait').mockResolvedValue('woken');
		const fetchFn = server(held, () => Promise.resolve(json(200, { id: 'a' })));
		await expect(request('/tasks', { fetchFn, timeoutMs: 10 })).resolves.toEqual({ id: 'a' });
	});

	it('leaves the timeout of an awake server as it is', async () => {
		vi.useRealTimers();
		install(server(up));
		const fetchFn = server(held);
		await expect(request('/tasks', { fetchFn, timeoutMs: 10 })).rejects.toMatchObject({
			kind: 'timeout'
		});
		expect(fetchFn).toHaveBeenCalledTimes(1);
	});

	it('asks whether the server is asleep when a read takes long', async () => {
		const probe = server(up);
		install(probe);
		const fetchFn = server(held);
		const got = expect(request('/tasks', { fetchFn, signal: AbortSignal.abort() })).rejects;
		await got.toMatchObject({ kind: 'aborted' });
		expect(probe).not.toHaveBeenCalled();

		const caller = new AbortController();
		const slow = expect(request('/tasks', { fetchFn, signal: caller.signal })).rejects;
		await vi.advanceTimersByTimeAsync(4_000);
		expect(probe).toHaveBeenCalledTimes(1);
		caller.abort();
		await slow.toMatchObject({ kind: 'aborted' });
	});
});
