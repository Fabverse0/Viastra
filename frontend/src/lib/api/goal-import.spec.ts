import { expect, it, vi } from 'vitest';
import { ApiError } from './client';
import { hasGoalImportProblems, importGoals } from './goal-import';

it('narrows problems from an import error', async () => {
	const problems = [{ line: 3, code: 'invalid_period' }];
	const fetchFn = vi.fn<typeof fetch>(() =>
		Promise.resolve(Response.json({ error: 'invalid_document', problems }, { status: 422 }))
	);
	const error = await importGoals({ markdown: '# Draft' }, { fetchFn }).catch(
		(err: unknown) => err
	);
	if (!hasGoalImportProblems(error)) throw new Error('Expected goal import problems');
	expect(error.details.problems.map(({ line, code }) => `${line}: ${code}`)).toEqual([
		'3: invalid_period'
	]);
});

it.each([
	{ problems: undefined },
	{ problems: {} },
	{ problems: [null] },
	{ problems: [{ line: '3', code: 'invalid_period' }] }
])('rejects malformed import problems $problems', ({ problems }) => {
	expect(hasGoalImportProblems(new ApiError('http', 422, 'invalid_document', { problems }))).toBe(
		false
	);
});

it('rejects other errors', () => {
	expect(hasGoalImportProblems(new ApiError('http', 422, 'document_too_large'))).toBe(false);
	expect(hasGoalImportProblems(new Error('Invalid document'))).toBe(false);
});
