import { expect, it, vi } from 'vitest';
import { clientId } from './client';
import { ApiError } from './client';
import { hasDataImportProblems, importData } from './data-import';

const file = new Blob(['PK'], { type: 'application/zip' });

it.each([
	{ options: {}, url: '/api/import?dryRun=true' },
	{ options: { dryRun: undefined }, url: '/api/import?dryRun=true' },
	{ options: { dryRun: false }, url: '/api/import?dryRun=false' }
])('sends the file itself to $url', async ({ options, url }) => {
	const result = { dryRun: options.dryRun !== false, counts: { areas: 7 } };
	const fetchFn = vi.fn<typeof fetch>(() => Promise.resolve(Response.json(result)));
	expect(await importData(file, { ...options, fetchFn })).toEqual(result);
	expect(fetchFn).toHaveBeenCalledOnce();
	const [target, init] = fetchFn.mock.calls[0];
	expect(target).toBe(url);
	expect(init?.method).toBe('POST');
	expect(init?.body).toBe(file);
	// Without a header the browser uses the type of the file.
	expect(init?.headers).toEqual({ 'X-Client-Id': clientId });
});

it('narrows problems from an import error', async () => {
	const problems = [
		{ table: 'goals', row: 3, id: 'x', field: 'areaId', code: 'unknown_reference' },
		{ code: 'refused_by_database' }
	];
	const fetchFn = vi.fn<typeof fetch>(() =>
		Promise.resolve(
			Response.json({ error: 'invalid_data', problems, hasMore: false }, { status: 422 })
		)
	);
	const error = await importData(file, { fetchFn }).catch((err: unknown) => err);
	if (!hasDataImportProblems(error)) throw new Error('Expected import problems');
	expect(error.details.problems).toEqual(problems);
	expect(error.details.hasMore).toBe(false);
});

it.each([
	{ problems: undefined, hasMore: false },
	{ problems: [], hasMore: undefined },
	{ problems: [null], hasMore: false },
	{ problems: [{ table: 'goals' }], hasMore: false },
	{ problems: [{ code: 'invalid_value', row: '3' }], hasMore: false },
	{ problems: [{ code: 'invalid_value', field: 3 }], hasMore: false }
])('rejects malformed import problems $problems', (details) => {
	expect(hasDataImportProblems(new ApiError('http', 422, 'invalid_data', details))).toBe(false);
});

it('rejects other errors', () => {
	expect(hasDataImportProblems(new ApiError('http', 409, 'account_not_empty'))).toBe(false);
	expect(hasDataImportProblems(new Error('invalid_data'))).toBe(false);
});
