import { pathSegment, request, type ApiOptions } from './client';

/**
 * When the user means to work on a one-off task. It never changes the due date. The date is one of
 * the user's own days, which run from 03:00 to 03:00, so 01:00 on Friday has the date of Thursday.
 */
export type TaskPlan = {
	date: string;
	/** HH:MM. */
	startTime: string;
	/** The next time that the clock shows it after the start, so 23:00 to 01:00 is two hours. */
	endTime: string;
};

/** The day an occurrence was moved to. Both times are null when it has no hours. */
export type OccurrencePlan = TaskPlan | { date: string; startTime: null; endTime: null };

export type CreateTaskInput = {
	title: string;
	notes?: string;
	areaId?: string | null;
	milestoneId?: string | null;
	dueDate?: string | null;
	recurrenceRule?: string | null;
	recurrenceStart?: string | null;
	completed?: boolean;
	/** Not for a recurring task. Its occurrences have plans, see planOccurrence. */
	plan?: TaskPlan | null;
};

export type PatchTaskInput = Partial<CreateTaskInput> & { archived?: boolean };

export type Task = Omit<Required<CreateTaskInput>, 'completed' | 'plan'> & {
	id: string;
	/** The API always sends it. */
	plan?: TaskPlan | null;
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
	/** Only open one-off tasks without a plan for today or later. */
	unscheduled?: boolean;
	limit?: number;
	cursor?: string;
};

export type TaskPage = { tasks: Task[]; nextCursor: string | null };
export type OccurrenceStatus = 'open' | 'done' | 'skipped';
export type TaskOccurrence = {
	task: Task;
	/** The date that the rule gives it, also after it was moved. It names the occurrence. */
	date: string;
	status: OccurrenceStatus;
	/** The day it is on now, when it was moved or has hours. The API always sends it. */
	plan?: OccurrencePlan | null;
	completedAt: string | null;
};

export type Focus = { date: string; focus: Task[] };
/** How many focuses a day had, and how many of them are done. */
export type FocusDay = { date: string; total: number; done: number };
/** Only days with a focus, oldest first. */
export type FocusDays = { from: string; to: string; days: FocusDay[] };

export type TaskDay = Focus & {
	dueTasks: Task[];
	/** Planned for the day, and not due on it or late. The API always sends it. */
	plannedTasks?: Task[];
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

/**
 * Moves one occurrence to another day, gives it hours, or puts it back with null. The date is the
 * one that the rule gives it. `occurrence_exists` means that the task is on that day already.
 */
export async function planOccurrence(
	id: string,
	date: string,
	plan: { date: string; startTime?: string | null; endTime?: string | null } | null,
	options?: ApiOptions
) {
	return request<TaskOccurrence>(`/tasks/${pathSegment(id)}/occurrences/${pathSegment(date)}`, {
		...options,
		method: 'PATCH',
		body: { plan }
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
