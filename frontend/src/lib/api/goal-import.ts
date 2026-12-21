import { request, type ApiOptions } from './client';
import type { ProgressType } from './goals';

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

export function importGoals(body: ImportGoalsInput, options?: ApiOptions) {
	return request<GoalImportResult>('/goals/import', { ...options, method: 'POST', body });
}
