import { expect, it, vi } from 'vitest';
import { importNotion } from './notion-import';

it.each([
	{ options: {}, url: '/api/import/notion?dryRun=true' },
	{ options: { dryRun: undefined }, url: '/api/import/notion?dryRun=true' },
	{ options: { dryRun: false }, url: '/api/import/notion?dryRun=false' }
])('sends the file as it is to $url', async ({ options, url }) => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json({ dryRun: true }));
	const file = new Blob(['zip'], { type: 'application/zip' });
	await importNotion(file, { ...options, fetchFn });
	expect(fetchFn).toHaveBeenCalledOnce();
	expect(fetchFn.mock.calls[0][0]).toBe(url);
	expect(fetchFn.mock.calls[0][1]).toMatchObject({ method: 'POST', body: file });
});
