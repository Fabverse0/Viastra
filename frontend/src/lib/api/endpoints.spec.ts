import { expect, it, vi } from 'vitest';
import { createArea, listAreas, patchArea, reorderAreas, type Area } from './areas';
import { googleLoginPath } from './auth';
import { ApiError } from './client';
import { getDailyLog, getTodayLog, listDailyLogs, patchDailyLog, type DailyLog } from './dailylog';
import { importGoals, type GoalImportResult } from './goal-import';
import {
	createGoal,
	createGoalEntry,
	createMilestone,
	getGoal,
	listGoals,
	listGoalEntries,
	patchGoal,
	patchGoalEntry,
	patchMilestone,
	reorderMilestones,
	type Goal,
	type GoalEntry,
	type Milestone
} from './goals';
import {
	createInboxItem,
	listInbox,
	patchInboxItem,
	processInboxItem,
	type InboxItem
} from './inbox';
import { createNote, getNote, listNotes, patchNote, type Note } from './notes';
import {
	createTask,
	getConsistency,
	getFocusDays,
	getTask,
	getTaskDay,
	listTasks,
	patchTask,
	planOccurrence,
	setFocus,
	setOccurrenceStatus,
	type Consistency,
	type Task
} from './tasks';
import { listTimeline, type TimelineItem } from './timeline';

const id = 'example';
const pathId = 'a/b?c';
const pathDate = '2027-01-01/extra?date';
const date = '2027-01-01';
const timestamp = '2027-01-01T00:00:00Z';
const area: Area = { id, name: 'Health', color: 'green', icon: 'heart-pulse', archivedAt: null };
const newGoal = {
	areaId: id,
	title: 'Read',
	startDate: date,
	endDate: '2027-12-31',
	progressType: 'auto'
} as const;
const goal: Goal = {
	...newGoal,
	id,
	description: '',
	status: 'active',
	manualProgress: 0,
	targetValue: null,
	unit: '',
	currentValue: null,
	progress: null,
	lastProgressAt: null,
	completedAt: null,
	archivedAt: null
};
const targetInput = { ...newGoal, progressType: 'target', targetValue: 12.5, unit: 'km' } as const;
const targetGoal: Goal = { ...goal, ...targetInput, currentValue: 0, progress: 0 };
const entryInput = { value: 0.25, note: 'Morning walk', date };
const entry: GoalEntry = {
	...entryInput,
	id,
	goalId: id,
	createdAt: timestamp,
	updatedAt: timestamp,
	archivedAt: null
};
const milestone: Milestone = {
	id,
	goalId: id,
	title: 'First book',
	dueDate: null,
	position: 1,
	celebrate: false,
	progress: 0,
	completedAt: null,
	archivedAt: null
};
const task: Task = {
	id,
	title: 'Read',
	notes: '',
	areaId: null,
	milestoneId: null,
	dueDate: null,
	recurrenceRule: null,
	recurrenceStart: null,
	plan: { date, startTime: '19:00', endTime: '20:00' },
	completedAt: null,
	archivedAt: null,
	createdAt: timestamp,
	updatedAt: timestamp
};
const inboxItem: InboxItem = {
	id,
	content: 'New idea',
	source: 'app',
	resultType: null,
	resultId: null,
	processedAt: null,
	createdAt: timestamp,
	updatedAt: timestamp,
	archivedAt: null
};
const note: Note = {
	id,
	title: 'Idea',
	body: '**Draft**',
	frontmatter: { tags: ['work'] },
	createdAt: timestamp,
	updatedAt: timestamp,
	archivedAt: null
};
const log: DailyLog = {
	id: null,
	date,
	mood: null,
	moodTags: [],
	note: '',
	gratitude: '',
	updatedAt: null
};
const event: TimelineItem = {
	id,
	type: 'mood.recorded',
	source: 'app',
	occurredAt: timestamp,
	day: date,
	entityType: 'daily_log',
	entityId: id,
	entityDate: date,
	goalId: null,
	mood: 4
};
const importResult: GoalImportResult = {
	dryRun: true,
	areas: [
		{
			name: 'Health',
			status: 'created',
			goals: [{ title: 'Walk', status: 'created', progressType: 'target', milestones: [] }]
		}
	],
	warnings: [],
	summary: { areasCreated: 0, goalsCreated: 0, goalsSkipped: 0, milestonesCreated: 0 }
};
const focus = { date, focus: [task] };
const consistency: Consistency = {
	from: date,
	to: date,
	done: 0,
	scheduled: 0,
	percent: null,
	days: [{ date, done: 0, scheduled: 0 }],
	tasks: []
};
const occurrence = { task, date, status: 'skipped', plan: null, completedAt: null };
const areaInput = { name: area.name, color: area.color, icon: area.icon };
const noteInput = { title: note.title, body: note.body, frontmatter: note.frontmatter };
const importInput = { markdown: '---\nformat: viastra-goals/v1\nperiod: 2027\n---', dryRun: true };

type EndpointCase = [
	method: string,
	path: string,
	call: (fetchFn: typeof fetch) => Promise<unknown>,
	response: object | undefined,
	body?: object
];

const cases: EndpointCase[] = [
	[
		'GET',
		'/areas?archived=true',
		(fetchFn) => listAreas({ archived: true }, { fetchFn }),
		{ areas: [area] }
	],
	['POST', '/areas', (fetchFn) => createArea(areaInput, { fetchFn }), area, areaInput],
	[
		'PATCH',
		'/areas/a%2Fb%3Fc',
		(fetchFn) => patchArea(pathId, { name: 'Reading' }, { fetchFn }),
		{ ...area, name: 'Reading' },
		{ name: 'Reading' }
	],
	['PUT', '/areas/order', (fetchFn) => reorderAreas([id], { fetchFn }), undefined, { ids: [id] }],
	[
		'GET',
		'/goals?areaId=example&status=active&archived=false',
		(fetchFn) => listGoals({ areaId: id, status: 'active', archived: false }, { fetchFn }),
		{ goals: [goal] }
	],
	[
		'GET',
		'/goals/a%2Fb%3Fc',
		(fetchFn) => getGoal(pathId, { fetchFn }),
		{ ...goal, milestones: [milestone] }
	],
	['POST', '/goals', (fetchFn) => createGoal(newGoal, { fetchFn }), goal, newGoal],
	['POST', '/goals', (fetchFn) => createGoal(targetInput, { fetchFn }), targetGoal, targetInput],
	[
		'GET',
		'/goals/a%2Fb%3Fc/entries?archived=false&limit=5&cursor=a%2Bb',
		(fetchFn) => listGoalEntries(pathId, { archived: false, limit: 5, cursor: 'a+b' }, { fetchFn }),
		{ entries: [entry], nextCursor: 'next' }
	],
	[
		'POST',
		'/goals/a%2Fb%3Fc/entries',
		(fetchFn) => createGoalEntry(pathId, entryInput, { fetchFn }),
		entry,
		entryInput
	],
	[
		'PATCH',
		'/goal-entries/a%2Fb%3Fc',
		(fetchFn) => patchGoalEntry(pathId, { archived: true, value: 1.25 }, { fetchFn }),
		{ ...entry, archivedAt: timestamp, value: 1.25 },
		{ archived: true, value: 1.25 }
	],
	[
		'PATCH',
		'/goals/a%2Fb%3Fc',
		(fetchFn) => patchGoal(pathId, { status: 'paused' }, { fetchFn }),
		{ ...goal, status: 'paused' },
		{ status: 'paused' }
	],
	[
		'POST',
		'/goals/a%2Fb%3Fc/milestones',
		(fetchFn) => createMilestone(pathId, { title: milestone.title }, { fetchFn }),
		milestone,
		{ title: milestone.title }
	],
	[
		'PUT',
		'/goals/a%2Fb%3Fc/milestones/order',
		(fetchFn) => reorderMilestones(pathId, [milestone.id], { fetchFn }),
		undefined,
		{ ids: [milestone.id] }
	],
	[
		'PATCH',
		'/milestones/a%2Fb%3Fc',
		(fetchFn) => patchMilestone(pathId, { dueDate: null }, { fetchFn }),
		milestone,
		{ dueDate: null }
	],
	[
		'POST',
		'/goals/import',
		(fetchFn) => importGoals(importInput, { fetchFn }),
		importResult,
		importInput
	],
	[
		'GET',
		'/tasks?areaId=example&milestoneId=example&status=open&archived=false&limit=5&cursor=a%2Bb%2F%3D',
		(fetchFn) =>
			listTasks(
				{ areaId: id, milestoneId: id, status: 'open', archived: false, limit: 5, cursor: 'a+b/=' },
				{ fetchFn }
			),
		{ tasks: [task], nextCursor: 'next' }
	],
	[
		'GET',
		'/tasks?unscheduled=true',
		(fetchFn) => listTasks({ unscheduled: true }, { fetchFn }),
		{ tasks: [task], nextCursor: null }
	],
	['GET', '/tasks/a%2Fb%3Fc', (fetchFn) => getTask(pathId, { fetchFn }), task],
	[
		'POST',
		'/tasks',
		(fetchFn) => createTask({ title: task.title }, { fetchFn }),
		task,
		{ title: task.title }
	],
	[
		'PATCH',
		'/tasks/a%2Fb%3Fc',
		(fetchFn) => patchTask(pathId, { areaId: null, completed: false }, { fetchFn }),
		task,
		{ areaId: null, completed: false }
	],
	[
		'GET',
		'/tasks/day/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => getTaskDay(pathDate, { fetchFn }),
		{
			...focus,
			dueTasks: [],
			plannedTasks: [task],
			overdueTasks: [],
			completedTasks: [],
			occurrences: [occurrence]
		}
	],
	['GET', '/tasks/consistency', (fetchFn) => getConsistency({}, { fetchFn }), consistency],
	[
		'GET',
		'/tasks/consistency?days=30',
		(fetchFn) => getConsistency({ days: 30 }, { fetchFn }),
		consistency
	],
	[
		'PUT',
		'/tasks/a%2Fb%3Fc/occurrences/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => setOccurrenceStatus(pathId, pathDate, 'skipped', { fetchFn }),
		occurrence,
		{ status: 'skipped' }
	],
	[
		'PATCH',
		'/tasks/a%2Fb%3Fc/occurrences/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => planOccurrence(pathId, pathDate, { date }, { fetchFn }),
		{ ...occurrence, plan: { date, startTime: null, endTime: null } },
		{ plan: { date } }
	],
	[
		'PATCH',
		'/tasks/a%2Fb%3Fc',
		(fetchFn) => patchTask(pathId, { plan: null }, { fetchFn }),
		{ ...task, plan: null },
		{ plan: null }
	],
	[
		'GET',
		'/focus?from=2027-01-01&to=2027-01-31',
		(fetchFn) => getFocusDays({ from: '2027-01-01', to: '2027-01-31' }, { fetchFn }),
		{ from: '2027-01-01', to: '2027-01-31', days: [{ date: '2027-01-04', total: 3, done: 2 }] }
	],
	[
		'PUT',
		'/focus/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => setFocus(pathDate, [id], { fetchFn }),
		focus,
		{ taskIds: [id] }
	],
	[
		'GET',
		'/inbox?status=pending&limit=10&cursor=next',
		(fetchFn) => listInbox({ status: 'pending', limit: 10, cursor: 'next' }, { fetchFn }),
		{ items: [inboxItem], nextCursor: null }
	],
	[
		'POST',
		'/inbox',
		(fetchFn) => createInboxItem({ content: inboxItem.content }, { fetchFn }),
		inboxItem,
		{ content: inboxItem.content }
	],
	[
		'PATCH',
		'/inbox/a%2Fb%3Fc',
		(fetchFn) => patchInboxItem(pathId, { archived: true }, { fetchFn }),
		{ ...inboxItem, archivedAt: timestamp },
		{ archived: true }
	],
	[
		'POST',
		'/inbox/a%2Fb%3Fc/process',
		(fetchFn) => processInboxItem(pathId, { type: 'note', title: note.title }, { fetchFn }),
		{ ...inboxItem, resultType: 'note', resultId: note.id, processedAt: timestamp },
		{ type: 'note', title: note.title }
	],
	[
		'GET',
		'/notes?archived=false&q=first+%26+second&limit=2&cursor=previous',
		(fetchFn) =>
			listNotes(
				{ archived: false, q: 'first & second', limit: 2, cursor: 'previous' },
				{ fetchFn }
			),
		{
			notes: [
				{ id, title: note.title, excerpt: note.body, updatedAt: timestamp, archivedAt: null }
			],
			nextCursor: 'next'
		}
	],
	['GET', '/notes/a%2Fb%3Fc', (fetchFn) => getNote(pathId, { fetchFn }), note],
	['POST', '/notes', (fetchFn) => createNote(noteInput, { fetchFn }), note, noteInput],
	[
		'PATCH',
		'/notes/a%2Fb%3Fc',
		(fetchFn) => patchNote(pathId, { frontmatter: {} }, { fetchFn }),
		{ ...note, frontmatter: {} },
		{ frontmatter: {} }
	],
	[
		'GET',
		'/daily-logs?from=2027-01-01&to=2027-01-02',
		(fetchFn) => listDailyLogs({ from: date, to: '2027-01-02' }, { fetchFn }),
		{ dailyLogs: [log] }
	],
	['GET', '/daily-logs/today', (fetchFn) => getTodayLog({ fetchFn }), log],
	[
		'GET',
		'/daily-logs/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => getDailyLog(pathDate, { fetchFn }),
		log
	],
	[
		'PATCH',
		'/daily-logs/2027-01-01%2Fextra%3Fdate',
		(fetchFn) => patchDailyLog(pathDate, { mood: null, moodTags: [] }, { fetchFn }),
		{ ...log, updatedAt: timestamp },
		{ mood: null, moodTags: [] }
	],
	[
		'GET',
		'/timeline?from=2027-01-01&to=2027-01-02&limit=2&cursor=previous',
		(fetchFn) =>
			listTimeline({ from: date, to: '2027-01-02', limit: 2, cursor: 'previous' }, { fetchFn }),
		{ items: [event], nextCursor: 'next' }
	]
];

it.each(cases)('%s /api%s', async (method, path, call, response, body) => {
	const fetchFn = vi.fn<typeof fetch>(() =>
		Promise.resolve(
			response === undefined ? new Response(null, { status: 204 }) : Response.json(response)
		)
	);
	await expect(call(fetchFn)).resolves.toEqual(response);
	expect(fetchFn).toHaveBeenCalledTimes(1);
	expect(fetchFn).toHaveBeenCalledWith(
		`/api${path}`,
		expect.objectContaining({ method, body: JSON.stringify(body) })
	);
});

it('exposes the Google login entry point for browser navigation', () => {
	expect(googleLoginPath).toBe('/api/auth/google/login');
});

it('rejects an empty goal ID asynchronously with an API error', async () => {
	const fetchFn = vi.fn<typeof fetch>();
	const result = getGoal('', { fetchFn });
	await expect(result).rejects.toBeInstanceOf(ApiError);
	await expect(result).rejects.toMatchObject({ kind: 'invalid_request' });
	expect(fetchFn).not.toHaveBeenCalled();
});
