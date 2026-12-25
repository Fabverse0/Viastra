import { pathSegment, request, type ApiOptions } from './client';

export type GoalStatus = 'active' | 'paused' | 'completed' | 'cancelled';
export type ProgressType = 'auto' | 'manual' | 'target';

type GoalFields = {
	areaId: string;
	title: string;
	description?: string;
	startDate: string;
	endDate: string;
	progressType: ProgressType;
	manualProgress?: number;
	targetValue?: number;
	unit?: string;
};

export type CreateGoalInput = GoalFields &
	({ progressType: 'target'; targetValue: number } | { progressType: 'auto' | 'manual' });

export type PatchGoalInput = Partial<GoalFields> & {
	status?: GoalStatus;
	archived?: boolean;
};

export type Goal = Omit<Required<GoalFields>, 'targetValue'> & {
	id: string;
	status: GoalStatus;
	progress: number | null;
	targetValue: number | null;
	currentValue: number | null;
	/**
	 * The last time a milestone or one of its tasks was done, or an entry added. A change of the
	 * manual percentage does not count. Null when nothing did.
	 */
	lastProgressAt: string | null;
	completedAt: string | null;
	archivedAt: string | null;
};

export type CreateGoalEntryInput = { value: number; note?: string; date?: string };

export type PatchGoalEntryInput = Partial<CreateGoalEntryInput> & { archived?: boolean };

export type GoalEntry = Required<CreateGoalEntryInput> & {
	id: string;
	goalId: string;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type GoalEntryPage = { entries: GoalEntry[]; nextCursor: string | null };
export type GoalEntryFilters = { archived?: boolean; limit?: number; cursor?: string };

export type CreateMilestoneInput = {
	title: string;
	dueDate?: string | null;
	celebrate?: boolean;
};

export type PatchMilestoneInput = Partial<CreateMilestoneInput> & {
	completed?: boolean;
	archived?: boolean;
};

export type Milestone = Required<CreateMilestoneInput> & {
	id: string;
	goalId: string;
	position: number;
	/** 0 to 100, the share this milestone adds to an automatic goal. */
	progress: number;
	completedAt: string | null;
	archivedAt: string | null;
};

export type GoalDetail = Goal & { milestones: Milestone[] };
export type GoalList = { goals: Goal[] };
export type GoalFilters = { areaId?: string; status?: GoalStatus; archived?: boolean };

export function listGoals(query: GoalFilters = {}, options?: ApiOptions) {
	return request<GoalList>('/goals', { ...options, query });
}

export async function getGoal(id: string, options?: ApiOptions) {
	return request<GoalDetail>(`/goals/${pathSegment(id)}`, options);
}

export function createGoal(body: CreateGoalInput, options?: ApiOptions) {
	return request<Goal>('/goals', { ...options, method: 'POST', body });
}

export async function patchGoal(id: string, body: PatchGoalInput, options?: ApiOptions) {
	return request<Goal>(`/goals/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

export function listGoalEntries(
	goalId: string,
	query: GoalEntryFilters = {},
	options?: ApiOptions
) {
	return request<GoalEntryPage>(`/goals/${pathSegment(goalId)}/entries`, { ...options, query });
}

export function createGoalEntry(goalId: string, body: CreateGoalEntryInput, options?: ApiOptions) {
	return request<GoalEntry>(`/goals/${pathSegment(goalId)}/entries`, {
		...options,
		method: 'POST',
		body
	});
}

export function patchGoalEntry(id: string, body: PatchGoalEntryInput, options?: ApiOptions) {
	return request<GoalEntry>(`/goal-entries/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

export async function createMilestone(
	goalId: string,
	body: CreateMilestoneInput,
	options?: ApiOptions
) {
	return request<Milestone>(`/goals/${pathSegment(goalId)}/milestones`, {
		...options,
		method: 'POST',
		body
	});
}

export async function patchMilestone(id: string, body: PatchMilestoneInput, options?: ApiOptions) {
	return request<Milestone>(`/milestones/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

export async function reorderMilestones(
	goalId: string,
	ids: readonly string[],
	options?: ApiOptions
) {
	return request<void>(`/goals/${pathSegment(goalId)}/milestones/order`, {
		...options,
		method: 'PUT',
		body: { ids }
	});
}
