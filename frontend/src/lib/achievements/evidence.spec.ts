import { describe, expect, it } from 'vitest';
import {
	addLink,
	isTooLong,
	linkHref,
	moveLink,
	newLink,
	removeLink,
	replaceLink,
	siteName,
	webAddress,
	withKeys
} from './evidence';

const link = (name: string) => ({ label: name, url: `https://${name}.test/` });
const [a, b, c] = ['a', 'b', 'c'].map(link);

describe('webAddress', () => {
	it('keeps an address as it was typed', () => {
		expect(webAddress(' https://a.test/B?c=1#d ')).toBe('https://a.test/B?c=1#d');
		expect(webAddress('http://localhost:3000/x')).toBe('http://localhost:3000/x');
	});
	it('completes an address without https', () => {
		expect(webAddress('github.com/viastra')).toBe('https://github.com/viastra');
	});
	it('refuses what the server refuses, and what is not an address', () => {
		for (const text of [
			'',
			'sertifikat',
			'javascript:alert(1)',
			'ftp://a.test',
			'mailto:a@a.test',
			'data:text/html,x',
			'https://',
			'https:/a.test',
			'https://user:secret@a.test',
			'user@a.test',
			'https://a.test/b c',
			'https://a.test\\@b.test',
			`https://a.test/${'x'.repeat(2000)}`
		]) {
			expect(webAddress(text), text).toBeUndefined();
		}
	});
});

it('tells an address that is too long from one that is wrong', () => {
	const rest = 'a.test/' + 'x'.repeat(1985);
	expect(isTooLong(` https://${rest} `)).toBe(false);
	expect(isTooLong(`https://${rest}x`)).toBe(true);
	// It is stored with https in front.
	expect(isTooLong(rest)).toBe(false);
	expect(isTooLong(`${rest}x`)).toBe(true);
	expect(isTooLong('sertifikat')).toBe(false);
});

it('only links to http and https', () => {
	expect(linkHref('https://a.test/')).toBe('https://a.test/');
	expect(linkHref('javascript:alert(1)')).toBeUndefined();
	expect(linkHref(' java\nscript:alert(1)')).toBeUndefined();
	expect(linkHref('a.test')).toBeUndefined();
});

it('names a link after its site when it has no name', () => {
	expect(siteName('https://www.credly.com/x')).toBe('credly.com');
	expect(newLink({ label: ' ', url: 'credly.com/x' })).toEqual({
		label: 'credly.com',
		url: 'https://credly.com/x'
	});
	expect(newLink({ label: ' Sertifikat ', url: 'https://a.test' })).toEqual({
		label: 'Sertifikat',
		url: 'https://a.test'
	});
	expect(newLink({ label: 'x', url: 'x' })).toBeUndefined();
});

describe('changing the newest list', () => {
	it('adds at the end, up to ten', () => {
		expect(addLink([a], b)).toEqual([a, b]);
		expect(addLink(Array(10).fill(a), b)).toBeUndefined();
	});
	it('finds a link that got another place meanwhile', () => {
		expect(replaceLink([c, a, b], { link: a, index: 0 }, link('z'))).toEqual([c, link('z'), b]);
		expect(removeLink([c, a, b], { link: a, index: 0 })).toEqual([c, b]);
		expect(moveLink([c, a, b], { link: a, index: 0 }, 1)).toEqual([c, b, a]);
	});
	it('does nothing to a link that is gone', () => {
		expect(replaceLink([b], { link: a, index: 0 }, c)).toBeUndefined();
		expect(removeLink([b], { link: a, index: 0 })).toBeUndefined();
		expect(moveLink([b], { link: a, index: 0 }, 1)).toBeUndefined();
	});
	it('tells two equal links apart by their place', () => {
		expect(removeLink([a, b, a], { link: a, index: 2 })).toEqual([a, b]);
	});
	it('stays inside the list', () => {
		expect(moveLink([a, b], { link: a, index: 0 }, -1)).toEqual([a, b]);
		expect(moveLink([a, b], { link: b, index: 1 }, 1)).toEqual([a, b]);
	});
});

it('gives equal links keys of their own', () => {
	const keys = withKeys([a, b, a]).map(({ key }) => key);
	expect(new Set(keys).size).toBe(3);
	expect(withKeys([b, a]).map(({ key }) => key)).toEqual([keys[1], keys[0]]);
});
