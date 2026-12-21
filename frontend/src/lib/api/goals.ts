import { pathSegment, request, type ApiOptions } from './client';

export type GoalStatus = 'active' | 'paused' | 'completed' | 'cancelled';
export type ProgressType = 'auto' | 'manual';

export type CreateGoalInput = {
	areaId: string;
	title: string;
	description?: string;
	startDate: string;
	endDate: string;
	progressType: ProgressType;
	manualProgress?: number;
};

export type PatchGoalInput = Partial<CreateGoalInput> & {
	status?: GoalStatus;
	archived?: boolean;
};

export type Goal = Required<CreateGoalInput> & {
	id: string;
	status: GoalStatus;
	progress: number | null;
	completedAt: string | null;
	archivedAt: string | null;
};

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
