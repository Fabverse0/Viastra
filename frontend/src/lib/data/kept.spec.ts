import { expect, it } from 'vitest';
import { withKept } from './kept';

const rows = (ids: string) => [...ids].map((id) => ({ id }));
const merge = (before: string, after: string, kept: string) =>
	withKept(rows(before), rows(after), (id) => kept.includes(id))
		.map(({ id }) => id)
		.join('');

it('drops rows that left and holds nothing', () => {
	expect(merge('abc', 'ac', '')).toBe('ac');
});

it('keeps a row with changes in its place', () => {
	expect(merge('abc', 'ac', 'b')).toBe('abc');
	expect(merge('abc', 'bc', 'a')).toBe('abc');
});

it('keeps a row that new ones pushed off the page', () => {
	expect(merge('abc', 'xab', 'c')).toBe('xabc');
});

it('does not repeat a row that is still there, and takes its new data', () => {
	const fresh = { id: 'b', title: 'new' };
	expect(withKept([{ id: 'b', title: 'old' }], [fresh], () => true)).toEqual([fresh]);
});

it('keeps several, also when nothing else is left', () => {
	expect(merge('abcd', '', 'bd')).toBe('bd');
	expect(merge('abcd', 'xa', 'bd')).toBe('xabd');
});
