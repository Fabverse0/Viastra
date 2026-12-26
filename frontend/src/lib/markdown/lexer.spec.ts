import { expect, it } from 'vitest';
import { lex, destination } from './lexer';

const id = '01900000-0000-7000-8000-0000000000a1';
const wiki = '[[goal:' + id + '|Plan **A**]]';

it('keeps wiki labels literal, including table separators and upper-case IDs', () => {
	expect(
		lex('Try ' + wiki.replace('|', '\\|').replace(id, id.toUpperCase()) + '!')[0]
	).toMatchObject({
		tokens: [
			{ type: 'text' },
			{ type: 'wiki', kind: 'goal', id, text: 'Plan **A**' },
			{ type: 'text' }
		]
	});
});

it('leaves escaped links, code, invalid IDs, and broken markers alone', () => {
	for (const text of [
		'\\' + wiki,
		'`' + wiki + '`',
		'~~~\n' + wiki + '\n~~~',
		wiki.slice(0, -1),
		'[[goal:../|bad]]'
	]) {
		expect(JSON.stringify(lex(text))).not.toContain('"type":"wiki"');
	}
});

it('retains raw HTML as text and survives broken Markdown and long words', () => {
	const html = '<script>alert(1)</script>';
	expect(lex(html)[0].raw).toBe(html);
	const word = 'x'.repeat(200_000);
	expect(lex('**[broken](' + word)[0].raw).toContain(word);
});

it.each([
	'javascript:alert(1)',
	'jAvAsCrIpT:1',
	'java\nscript:1',
	'data:text/html,h',
	'//evil.test',
	'/\\evil.test',
	'/api/auth/logout',
	'/notes/../api',
	'/tasks/%2E%2e/api',
	'file:///etc',
	'https://',
	'javascript&#58;1'
])('rejects %s', (href) => {
	expect(destination(href)).toBeUndefined();
});

it.each([
	'http://a.test',
	'https://a.test/path',
	'mailto:a@b.test',
	'/notes/' + id,
	'/goals?archived=true',
	'/achievements/01900000-0000-7000-8000-000000000001',
	'/reviews/weekly/2027-01-04',
	'/vision?view=board',
	'/calendar?view=day&date=2027-01-04',
	'/'
])('allows %s', (href) => {
	expect(destination(href)?.href).toBe(href);
});

// marked takes quadratic time on many unclosed brackets: 200 KB of "![" froze the tab for 40 seconds.
it('shows a text with thousands of brackets as written instead of reading it', () => {
	const source = '# Title\n' + '!['.repeat(3_001);
	expect(lex(source)).toEqual([{ type: 'code', raw: source, text: source }]);
});

// People writing on a phone expect the line to end where they pressed Enter.
it('keeps single line breaks', () => {
	expect(lex('satu\ndua')[0]).toMatchObject({
		tokens: [{ type: 'text' }, { type: 'br' }, { type: 'text' }]
	});
});
