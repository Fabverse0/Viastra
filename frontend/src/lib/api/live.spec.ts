import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clientId } from './client';
import { connectLive } from './live';

const CONNECTING = 0;
const CLOSED = 2;

class FakeSource extends EventTarget {
	static all: FakeSource[] = [];
	readonly CLOSED = CLOSED;
	readyState = CONNECTING;

	constructor(readonly url: string) {
		super();
		FakeSource.all.push(this);
	}

	close() {
		this.readyState = CLOSED;
	}

	changed() {
		this.readyState = 1;
		this.dispatchEvent(new Event('changed'));
	}

	/** The browser connects again by itself after a lost connection, but not after a refused one. */
	fail(readyState: number) {
		this.readyState = readyState;
		this.dispatchEvent(new Event('error'));
	}
}

class FakePage extends EventTarget {
	constructor(public visibilityState: DocumentVisibilityState = 'visible') {
		super();
	}

	show(visibilityState: DocumentVisibilityState) {
		this.visibilityState = visibilityState;
		this.dispatchEvent(new Event('visibilitychange'));
	}
}

const answer = (status: number) => () => Promise.resolve(new Response('{}', { status }));

function start(me: () => Promise<Response> = answer(200), page = new FakePage()) {
	const onChange = vi.fn();
	const onSignedOut = vi.fn();
	const fetchFn = vi.fn<typeof fetch>(me);
	const stop = connectLive({
		onChange,
		onSignedOut,
		fetchFn,
		page,
		createSource: (url) => new FakeSource(url) as unknown as EventSource
	});
	return { page, onChange, onSignedOut, fetchFn, stop };
}

const latest = () => FakeSource.all.at(-1)!;
const settle = () => vi.advanceTimersByTimeAsync(0);

describe('connectLive', () => {
	beforeEach(() => {
		FakeSource.all = [];
		vi.useFakeTimers();
	});
	afterEach(() => vi.useRealTimers());

	it('connects with the ID that the server accepts and changes are sent with', () => {
		start();
		expect(latest().url).toBe(`/api/events?client=${clientId}`);
		expect(clientId).toMatch(/^[a-f0-9]{32}$/);
	});

	it('reports every event, so also each new connection of the browser', async () => {
		const { onChange, fetchFn } = start();
		latest().changed();
		latest().fail(CONNECTING);
		await vi.advanceTimersByTimeAsync(60_000);
		expect(onChange).toHaveBeenCalledTimes(1);
		latest().changed();
		expect(onChange).toHaveBeenCalledTimes(2);
		expect(FakeSource.all).toHaveLength(1);
		expect(fetchFn).not.toHaveBeenCalled();
	});

	it('stops for good when the session has ended', async () => {
		const { page, onSignedOut, fetchFn } = start(answer(401));
		latest().fail(CLOSED);
		await settle();
		expect(fetchFn).toHaveBeenCalledWith('/api/me', expect.anything());
		expect(onSignedOut).toHaveBeenCalledTimes(1);
		page.show('visible');
		await vi.advanceTimersByTimeAsync(3_600_000);
		expect(FakeSource.all).toHaveLength(1);
	});

	it.each([200, 503])('tries again ever more slowly when /me answers %i', async (status) => {
		const { onSignedOut } = start(answer(status));
		for (const wait of [5_000, 10_000, 20_000, 40_000, 80_000, 160_000, 300_000, 300_000]) {
			const before = FakeSource.all.length;
			latest().fail(CLOSED);
			await vi.advanceTimersByTimeAsync(wait - 1);
			expect(FakeSource.all).toHaveLength(before);
			await vi.advanceTimersByTimeAsync(1);
			expect(FakeSource.all).toHaveLength(before + 1);
		}
		latest().changed();
		latest().fail(CLOSED);
		const before = FakeSource.all.length;
		await vi.advanceTimersByTimeAsync(5_000);
		expect(FakeSource.all).toHaveLength(before + 1);
		expect(onSignedOut).not.toHaveBeenCalled();
	});

	it('does not take a missing answer of /me for the end of the session', async () => {
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout');
		const { onSignedOut } = start(() => Promise.reject(new TypeError('network error')));
		latest().fail(CLOSED);
		await vi.advanceTimersByTimeAsync(5_000);
		expect(FakeSource.all).toHaveLength(2);

		timeoutFn.mockReturnValue(AbortSignal.abort(new DOMException('Timed out', 'TimeoutError')));
		try {
			latest().fail(CLOSED);
			await vi.advanceTimersByTimeAsync(10_000);
		} finally {
			timeoutFn.mockRestore();
		}
		expect(FakeSource.all).toHaveLength(3);
		expect(onSignedOut).not.toHaveBeenCalled();
	});

	it('waits for a page that starts out hidden', () => {
		const { page } = start(answer(200), new FakePage('hidden'));
		expect(FakeSource.all).toHaveLength(0);
		page.show('visible');
		expect(FakeSource.all).toHaveLength(1);
	});

	it('is only connected while the page is visible', () => {
		const { page } = start();
		page.show('hidden');
		expect(latest().readyState).toBe(CLOSED);
		expect(FakeSource.all).toHaveLength(1);
		page.show('visible');
		expect(FakeSource.all).toHaveLength(2);
		expect(latest().readyState).toBe(CONNECTING);
	});

	it.each(['before', 'after'])(
		'hiding the page %s the answer of /me cancels the retry',
		async (when) => {
			const { page } = start();
			latest().fail(CLOSED);
			if (when === 'after') await settle();
			page.show('hidden');
			await vi.advanceTimersByTimeAsync(3_600_000);
			expect(FakeSource.all).toHaveLength(1);
		}
	);

	it('closes when asked and does not come back', async () => {
		const { page, stop, onSignedOut } = start(answer(401));
		latest().fail(CLOSED);
		stop();
		page.show('visible');
		await vi.advanceTimersByTimeAsync(3_600_000);
		expect(latest().readyState).toBe(CLOSED);
		expect(FakeSource.all).toHaveLength(1);
		expect(onSignedOut).not.toHaveBeenCalled();
	});
});
