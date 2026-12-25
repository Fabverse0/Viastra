import { expect, it, vi } from 'vitest';
import { collectPages } from './pages';

const source = new Map([
	[undefined, { items: ['a'], nextCursor: '1' }],
	['1', { items: ['b'], nextCursor: '2' }],
	['2', { items: ['c'], nextCursor: null }]
]);
const load = (cursor?: string) => Promise.resolve(source.get(cursor)!);
const read = (page: { items: string[] }) => page.items;

it('loads as many pages as were opened', async () => {
	expect(await collectPages(2, load, read)).toEqual({ items: ['a', 'b'], hasMore: true });
});

it('stops at the last page', async () => {
	const spy = vi.fn(load);
	expect(await collectPages(9, spy, read)).toEqual({ items: ['a', 'b', 'c'], hasMore: false });
	expect(spy).toHaveBeenCalledTimes(3);
});
