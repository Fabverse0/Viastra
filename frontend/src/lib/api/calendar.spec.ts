import { expect, it, vi } from 'vitest';
import {
	createEvent,
	getCalendar,
	getEvent,
	listEvents,
	patchEvent,
	patchEventOccurrence,
	type Calendar,
	type CalendarEvent,
	type EventTiming
} from './calendar';
import { ApiError } from './client';

const id = 'example';
const pathId = 'a/b?c';
const timestamp = '2027-01-01T00:00:00Z';
const hours: EventTiming = {
	allDay: false,
	startDate: '2027-01-07',
	startTime: '08:00',
	endDate: '2027-01-07',
	endTime: '09:40',
	startsAt: '2027-01-07T01:00:00Z',
	endsAt: '2027-01-07T02:40:00Z'
};
const lecture: CalendarEvent = {
	...hours,
	id,
	title: 'Lecture',
	notes: '',
	areaId: null,
	recurrenceRule: 'FREQ=WEEKLY',
	changes: [
		{ occurrenceDate: '2027-01-14', cancelled: true, move: null },
		{ occurrenceDate: '2027-01-21', cancelled: false, move: hours }
	],
	createdAt: timestamp,
	updatedAt: timestamp,
	archivedAt: null
};
const calendar: Calendar = {
	from: '2027-01-04',
	to: '2027-01-10',
	events: [
		{ ...hours, id, title: 'Lecture', areaId: null, occurrenceDate: '2027-01-07', moved: false }
	],
	tasks: [
		{
			id,
			title: 'Run',
			areaId: null,
			milestoneId: null,
			status: 'open',
			date: '2027-01-06',
			startTime: null,
			endTime: null,
			startsAt: null,
			endsAt: null,
			occurrenceDate: '2027-01-07',
			moved: true
		}
	],
	deadlines: [
		{
			type: 'task',
			id,
			goalId: null,
			title: 'Report',
			areaId: null,
			date: '2027-01-08',
			done: false
		}
	]
};
const created = {
	title: 'Lecture',
	startDate: '2027-01-07',
	startTime: '08:00',
	endTime: '09:40',
	recurrenceRule: 'FREQ=WEEKLY'
};
const moved = { move: { startDate: '2027-01-15', endDate: '2027-01-15' } };

type Case = [
	method: string,
	path: string,
	call: (fetchFn: typeof fetch) => Promise<unknown>,
	response: object,
	body?: object
];

it.each<Case>([
	[
		'GET',
		'/calendar?from=2027-01-04&to=2027-01-10',
		(fetchFn) => getCalendar({ from: '2027-01-04', to: '2027-01-10' }, { fetchFn }),
		calendar
	],
	[
		'GET',
		'/calendar/events?archived=true&limit=5&cursor=a%2Bb',
		(fetchFn) => listEvents({ archived: true, limit: 5, cursor: 'a+b' }, { fetchFn }),
		{ events: [lecture], nextCursor: null }
	],
	['GET', '/calendar/events/a%2Fb%3Fc', (fetchFn) => getEvent(pathId, { fetchFn }), lecture],
	['POST', '/calendar/events', (fetchFn) => createEvent(created, { fetchFn }), lecture, created],
	[
		'PATCH',
		'/calendar/events/a%2Fb%3Fc',
		(fetchFn) => patchEvent(pathId, { archived: true }, { fetchFn }),
		{ ...lecture, archivedAt: timestamp },
		{ archived: true }
	],
	[
		'PATCH',
		'/calendar/events/a%2Fb%3Fc/occurrences/2027-01-14%2Fx',
		(fetchFn) => patchEventOccurrence(pathId, '2027-01-14/x', moved, { fetchFn }),
		lecture,
		moved
	]
])('%s %s', async (method, path, call, response, body) => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(response));
	await expect(call(fetchFn)).resolves.toEqual(response);
	const [url, init] = fetchFn.mock.calls[0];
	expect([url, init?.method]).toEqual([`/api${path}`, method]);
	expect(init?.body).toBe(body && JSON.stringify(body));
});

it('refuses an ID that would change the path', async () => {
	const fetchFn = vi.fn<typeof fetch>();
	await expect(getEvent('..', { fetchFn })).rejects.toBeInstanceOf(ApiError);
	await expect(patchEventOccurrence(id, '.', {}, { fetchFn })).rejects.toBeInstanceOf(ApiError);
	expect(fetchFn).not.toHaveBeenCalled();
});
