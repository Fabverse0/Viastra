import { pathSegment, request, type ApiOptions } from './client';

export type CreateTaskInput = {
	title: string;
	notes?: string;
	areaId?: string | null;
	milestoneId?: string | null;
	dueDate?: string | null;
	recurrenceRule?: string | null;
	recurrenceStart?: string | null;
	completed?: boolean;
};

export type PatchTaskInput = Partial<CreateTaskInput> & { archived?: boolean };

export type Task = Omit<Required<CreateTaskInput>, 'completed'> & {
	id: string;
	completedAt: string | null;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type TaskFilters = {
	/** Includes the tasks of milestones whose goal is in this area. */
	areaId?: string;
	milestoneId?: string;
	archived?: boolean;
	status?: 'open' | 'completed';
	limit?: number;
	cursor?: string;
};

export type TaskPage = { tasks: Task[]; nextCursor: string | null };
export type OccurrenceStatus = 'open' | 'done' | 'skipped';
export type TaskOccurrence = {
	task: Task;
	date: string;
	status: OccurrenceStatus;
	completedAt: string | null;
};

export type Focus = { date: string; focus: Task[] };
/** How many focuses a day had, and how many of them are done. */
export type FocusDay = { date: string; total: number; done: number };
/** Only days with a focus, oldest first. */
export type FocusDays = { from: string; to: string; days: FocusDay[] };

export type TaskDay = Focus & {
	dueTasks: Task[];
	occurrences: TaskOccurrence[];
	completedTasks: Task[];
	overdueTasks: Task[];
};

/** Occurrences of recurring tasks. The percentage is null when nothing was scheduled. */
export type ConsistencySummary = { done: number; scheduled: number; percent: number | null };

export type Consistency = ConsistencySummary & {
	from: string;
	to: string;
	days: { date: string; done: number; scheduled: number }[];
	/** Only tasks with a counted occurrence in the window, oldest task first. */
	tasks: { id: string; title: string; done: number; scheduled: number }[];
};

export function listTasks(query: TaskFilters = {}, options?: ApiOptions) {
	return request<TaskPage>('/tasks', { ...options, query });
}

export async function getTask(id: string, options?: ApiOptions) {
	return request<Task>(`/tasks/${pathSegment(id)}`, options);
}

export function createTask(body: CreateTaskInput, options?: ApiOptions) {
	return request<Task>('/tasks', { ...options, method: 'POST', body });
}

export async function patchTask(id: string, body: PatchTaskInput, options?: ApiOptions) {
	return request<Task>(`/tasks/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

export async function getTaskDay(date: string, options?: ApiOptions) {
	return request<TaskDay>(`/tasks/day/${pathSegment(date)}`, options);
}

export function getConsistency(query: { days?: number } = {}, options?: ApiOptions) {
	return request<Consistency>('/tasks/consistency', { ...options, query });
}

export async function setOccurrenceStatus(
	id: string,
	date: string,
	status: OccurrenceStatus,
	options?: ApiOptions
) {
	return request<TaskOccurrence>(`/tasks/${pathSegment(id)}/occurrences/${pathSegment(date)}`, {
		...options,
		method: 'PUT',
		body: { status }
	});
}

/** At most 366 days, both ends included. */
export function getFocusDays(range: { from: string; to: string }, options?: ApiOptions) {
	return request<FocusDays>('/focus', { ...options, query: range });
}

export async function setFocus(date: string, taskIds: readonly string[], options?: ApiOptions) {
	return request<Focus>(`/focus/${pathSegment(date)}`, {
		...options,
		method: 'PUT',
		body: { taskIds }
	});
}
