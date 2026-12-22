import { expect, it, vi } from 'vitest';
import { getLinks, linkMarkdown, type ItemLinks } from './links';

const id = '01900000-0000-7000-8000-000000000001';
const empty = { title: null, date: null, kind: null, goalId: null, archived: false };
const found: ItemLinks = {
	links: {
		items: [{ ...empty, type: 'milestone', id: 'milestone', title: 'Run 5 km', goalId: 'goal' }],
		hasMore: true
	},
	backlinks: {
		items: [
			{ ...empty, type: 'review', id: 'review', date: '2027-01-04', kind: 'weekly' },
			{ ...empty, type: 'note', id: 'note', title: 'Training', archived: true }
		],
		hasMore: false
	}
};

it('reads the links of an item', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(found));
	await expect(getLinks('goal', 'a/b', { fetchFn })).resolves.toEqual(found);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/links/goal/a%2Fb',
		expect.objectContaining({ method: 'GET' })
	);
});

it('reports an unknown item with its code', async () => {
	const fetchFn = vi
		.fn<typeof fetch>()
		.mockResolvedValue(Response.json({ error: 'not_found' }, { status: 404 }));
	await expect(getLinks('note', id, { fetchFn })).rejects.toMatchObject({
		kind: 'http',
		status: 404,
		code: 'not_found'
	});
});

it.each([
	['Run 5 km', `[[goal:${id}|Run 5 km]]`],
	[' House [dream]\n| sea ', `[[goal:${id}|House (dream) - sea]]`],
	[' ', `[[goal:${id}]]`],
	[undefined, `[[goal:${id}]]`]
])('writes a link with the label %j', (label, markdown) => {
	expect(linkMarkdown('goal', id, label)).toBe(markdown);
});
