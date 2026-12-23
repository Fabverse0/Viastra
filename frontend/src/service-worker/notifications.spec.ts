import { describe, expect, it, vi } from 'vitest';
import { isOpenPathMessage, openPath, readPush, safePath } from './notifications.js';

const origin = 'https://viastra.example';

describe('safePath', () => {
	it.each([
		['/log', '/log'],
		['/goals?area=1#top', '/goals?area=1#top'],
		[`${origin}/tasks`, '/tasks'],
		['/search?q=50%25%20lari', '/search?q=50%25%20lari']
	])('opens %s', (target, path) => {
		expect(safePath(target, origin)).toBe(path);
	});

	it.each([
		'https://evil.example/log',
		'//evil.example/log',
		'/\\evil.example/log',
		'http://viastra.example/log',
		'javascript:alert(1)',
		'data:text/html,x',
		'/api/auth/logout',
		'/x/../api/export',
		'/%61pi/export',
		'/api%2Fexport',
		`${origin}//evil.example`,
		`${origin}/x/..//evil.example`,
		'/%',
		'https://',
		undefined,
		7
	])('opens the start page instead of %s', (target) => {
		expect(safePath(target, origin)).toBe('/');
	});
});

describe('readPush', () => {
	it('reads what the server sends', () => {
		const sent = { title: 'Check-in', body: 'Hi', tag: 'check_in:1', url: '/log', lang: 'en' };
		expect(readPush(JSON.stringify(sent), origin)).toEqual({
			title: 'Check-in',
			body: 'Hi',
			tag: 'check_in:1',
			lang: 'en',
			path: '/log'
		});
	});

	it.each([undefined, '', 'text', 'null', '7', '{"title":3,"url":"https://evil.example"}'])(
		'still has something to show for %s',
		(text) => {
			expect(readPush(text, origin)).toEqual({
				title: 'Viastra',
				body: '',
				tag: undefined,
				lang: undefined,
				path: '/'
			});
		}
	);
});

it('recognizes its own message to a window', () => {
	expect(isOpenPathMessage({ type: 'open-path', path: '/log' })).toBe(true);
	for (const data of [null, 'open-path', { type: 'open-path' }, { type: 'other', path: '/log' }]) {
		expect(isOpenPathMessage(data)).toBe(false);
	}
});

describe('openPath', () => {
	const window = (focused: boolean) => ({ focused, focus: vi.fn(), postMessage: vi.fn() });
	/** Every window here was loaded without the worker, for example after a hard reload. */
	const uncontrolled = (...windows: ReturnType<typeof window>[]) => {
		const openWindow = vi.fn();
		const matchAll = (options: { includeUncontrolled: boolean }) =>
			Promise.resolve(options.includeUncontrolled ? windows : []);
		return { openWindow, clients: { openWindow, matchAll } };
	};

	it('uses the window in front, even when the worker does not control it', async () => {
		const [back, front] = [window(false), window(true)];
		const { clients, openWindow } = uncontrolled(back, front);
		await openPath(clients, '/log');
		expect(front.focus).toHaveBeenCalledOnce();
		expect(front.postMessage).toHaveBeenCalledWith({ type: 'open-path', path: '/log' });
		expect(back.postMessage).not.toHaveBeenCalled();
		expect(openWindow).not.toHaveBeenCalled();
	});

	it('opens a window when there is none', async () => {
		const { clients, openWindow } = uncontrolled();
		await openPath(clients, '/log');
		expect(openWindow).toHaveBeenCalledWith('/log');
	});
});
