import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, request } from '#lib/api/client.js';
import { noteSignedOut, session, watchUser } from './session.svelte';

function fakePage(visibilityState = 'hidden') {
	const page = Object.assign(new EventTarget(), { visibilityState });
	return page as typeof page & Pick<Document, 'visibilityState'>;
}

/** Whether the session counts as ended after coming back to the page. */
async function comeBack(answer: () => Promise<Response>, endedBefore: boolean) {
	session.ended = endedBefore;
	const page = fakePage();
	const fetchFn = vi.fn(answer);
	const stop = watchUser('me', { page, focus: new EventTarget(), fetchFn });
	page.visibilityState = 'visible';
	page.dispatchEvent(new Event('visibilitychange'));
	await new Promise((resolve) => setTimeout(resolve));
	stop();
	page.dispatchEvent(new Event('visibilitychange'));
	expect(fetchFn).toHaveBeenCalledOnce();
	return session.ended;
}

const as = (id: string) => () => Promise.resolve(Response.json({ id }));
const signedOut = () => Promise.resolve(new Response('{}', { status: 401 }));
const offline = () => Promise.reject(new TypeError('offline'));

afterEach(() => (session.ended = false));

describe('watchUser', () => {
	it('continues when the same person signed in again', async () => {
		expect(await comeBack(as('me'), true)).toBe(false);
	});

	it('ends the session when somebody else signed in, or nobody is', async () => {
		expect(await comeBack(as('other'), false)).toBe(true);
		expect(await comeBack(as('other'), true)).toBe(true);
		expect(await comeBack(signedOut, false)).toBe(true);
	});

	it('changes nothing without a connection', async () => {
		expect(await comeBack(offline, true)).toBe(true);
		expect(await comeBack(offline, false)).toBe(false);
	});

	it('also looks when a window beside another one gets the focus, but once at a time', async () => {
		const page = fakePage('visible');
		const focus = new EventTarget();
		const fetchFn = vi.fn(as('other'));
		const stop = watchUser('me', { page, focus, fetchFn });
		focus.dispatchEvent(new Event('focus'));
		page.dispatchEvent(new Event('visibilitychange'));
		await new Promise((resolve) => setTimeout(resolve));
		stop();
		expect(fetchFn).toHaveBeenCalledOnce();
		expect(session.ended).toBe(true);
	});

	it('asks nothing while the page is hidden', () => {
		const page = fakePage();
		const fetchFn = vi.fn();
		const stop = watchUser('me', { page, focus: new EventTarget(), fetchFn });
		page.dispatchEvent(new Event('visibilitychange'));
		stop();
		expect(fetchFn).not.toHaveBeenCalled();
	});
});

describe('an ended session', () => {
	it('refuses to write without asking the server, but still reads', async () => {
		noteSignedOut(new ApiError('http', 401));
		const fetchFn = vi.fn(() => Promise.resolve(Response.json({})));
		const write = request('/tasks', { method: 'POST', body: {}, fetchFn });
		await expect(write).rejects.toMatchObject({ isUnauthenticated: true });
		expect(fetchFn).not.toHaveBeenCalled();
		await request('/tasks', { fetchFn });
		expect(fetchFn).toHaveBeenCalledOnce();
	});

	it('writes again once it continues', async () => {
		session.ended = true;
		session.ended = false;
		const fetchFn = vi.fn(() => Promise.resolve(Response.json({})));
		await request('/tasks', { method: 'POST', body: {}, fetchFn });
		expect(fetchFn).toHaveBeenCalledOnce();
	});
});
