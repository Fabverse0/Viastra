import { expect, it, vi } from 'vitest';
import { search, type SearchPage } from './search';

const page: SearchPage = {
	results: [
		{
			type: 'milestone',
			id: 'milestone',
			title: 'Run 5 km',
			snippet: '',
			date: null,
			kind: null,
			goalId: 'goal',
			completed: true
		},
		{
			type: 'review',
			id: 'review',
			title: null,
			snippet: 'Went for a run',
			date: '2027-01-04',
			kind: 'weekly',
			goalId: null,
			completed: false
		}
	],
	hasMore: true
};

it('searches with encoded text, joined types and a limit', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(page));
	await expect(
		search({ q: 'run & "5 km"', types: ['milestone', 'review'], limit: 2 }, { fetchFn })
	).resolves.toEqual(page);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/search?q=run+%26+%225+km%22&types=milestone%2Creview&limit=2',
		expect.objectContaining({ method: 'GET' })
	);
});

it.each([undefined, []])('searches every type when types is %j', async (types) => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(page));
	await search({ q: 'run', types }, { fetchFn });
	expect(fetchFn).toHaveBeenCalledWith('/api/search?q=run', expect.anything());
});

it('reports a refused search with its code', async () => {
	const fetchFn = vi
		.fn<typeof fetch>()
		.mockResolvedValue(Response.json({ error: 'invalid_query' }, { status: 422 }));
	await expect(search({ q: '' }, { fetchFn })).rejects.toMatchObject({
		kind: 'http',
		status: 422,
		code: 'invalid_query'
	});
});
