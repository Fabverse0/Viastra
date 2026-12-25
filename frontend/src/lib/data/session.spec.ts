import { afterEach, expect, it, vi } from 'vitest';
import { session, watchSignIn } from './session.svelte';

function fakePage(visibilityState = 'hidden') {
	const page = Object.assign(new EventTarget(), { visibilityState });
	return page as typeof page & Pick<Document, 'visibilityState'>;
}

async function comeBack(answer: () => Promise<Response>) {
	session.ended = true;
	const page = fakePage();
	const fetchFn = vi.fn(answer);
	const stop = watchSignIn('me', { page, fetchFn });
	page.visibilityState = 'visible';
	page.dispatchEvent(new Event('visibilitychange'));
	await new Promise((resolve) => setTimeout(resolve));
	stop();
	page.dispatchEvent(new Event('visibilitychange'));
	expect(fetchFn).toHaveBeenCalledOnce();
	return session.ended;
}

afterEach(() => (session.ended = false));

it('notices that the same person signed in again', async () => {
	expect(await comeBack(() => Promise.resolve(Response.json({ id: 'me' })))).toBe(false);
});

it('does not continue as somebody else', async () => {
	expect(await comeBack(() => Promise.resolve(Response.json({ id: 'other' })))).toBe(true);
});

it.each([
	['is still signed out', () => Promise.resolve(new Response('{}', { status: 401 }))],
	['has no connection', () => Promise.reject(new TypeError('offline'))]
])('keeps the message when the page %s', async (_, answer) => {
	expect(await comeBack(answer)).toBe(true);
});

it('asks nothing while the page is hidden', () => {
	const page = fakePage();
	const fetchFn = vi.fn();
	const stop = watchSignIn('me', { page, fetchFn });
	page.dispatchEvent(new Event('visibilitychange'));
	stop();
	expect(fetchFn).not.toHaveBeenCalled();
});
