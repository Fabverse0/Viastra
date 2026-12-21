import { ApiError, request, type ApiOptions } from './client';
import type { ProgressType } from './goals';

/** The backend defaults dryRun to true and saves only when it is explicitly false. */
export type ImportGoalsInput = { markdown: string; dryRun?: boolean };
export type GoalImportIssue = { line: number; code: string };

export type GoalImportResult = {
	dryRun: boolean;
	areas: {
		name: string;
		status: 'existing' | 'created';
		goals: {
			title: string;
			status: 'created' | 'skipped';
			progressType: ProgressType;
			milestones: { title: string; dueDate: string | null; celebrate: boolean }[];
		}[];
	}[];
	warnings: GoalImportIssue[];
	summary: {
		areasCreated: number;
		goalsCreated: number;
		goalsSkipped: number;
		milestonesCreated: number;
	};
};

export function hasGoalImportProblems(
	error: unknown
): error is ApiError & { readonly details: { readonly problems: GoalImportIssue[] } } {
	if (!(error instanceof ApiError) || error.code !== 'invalid_document') return false;
	const problems = error.details.problems;
	return (
		Array.isArray(problems) &&
		problems.every(
			(issue: unknown) =>
				issue !== null &&
				typeof issue === 'object' &&
				'line' in issue &&
				typeof issue.line === 'number' &&
				Number.isInteger(issue.line) &&
				'code' in issue &&
				typeof issue.code === 'string'
		)
	);
}

/** Previews the import unless dryRun is explicitly false. */
export function importGoals(body: ImportGoalsInput, options?: ApiOptions) {
	return request<GoalImportResult>('/goals/import', { ...options, method: 'POST', body });
}
