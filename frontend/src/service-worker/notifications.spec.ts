import { describe, expect, it } from 'vitest';
import { isOpenPathMessage, readPush, safePath } from './notifications.js';

const origin = 'https://viastra.example';

describe('safePath', () => {
	it.each([
		['/log', '/log'],
		['/goals?area=1#top', '/goals?area=1#top'],
		[`${origin}/tasks`, '/tasks']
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
