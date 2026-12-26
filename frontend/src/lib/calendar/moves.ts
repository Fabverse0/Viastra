import {
	getEvent,
	patchEvent,
	patchEventOccurrence,
	type CalendarEventItem,
	type PatchEventOccurrenceInput
} from '#lib/api/calendar.js';
import { getTask, patchTask, planOccurrence, type Task, type TaskPlan } from '#lib/api/tasks.js';
import { addDays, daysBetween } from '#lib/dates.js';
import type { Entry } from './entries';
import { timesOf } from './event-form';
import { DAY, SNAP, clockAt, minutesInto } from './hours';

/**
 * Where something is dropped, in minutes after 03:00 of the date. Without a start it keeps its
 * hours, and null means the row for whole days.
 */
export type Slot = { date: string; start?: number | null; end?: number };

export type Change = {
	save: () => Promise<unknown>;
	undo: () => Promise<unknown>;
	/** Whether it is about one date of something that repeats. */
	single: boolean;
};

/** What a task gets when it had no hours yet. */
const NEW_LENGTH = 60;

/** Whether something can be dropped on the hours, on the row for whole days, or on a month. */
export function accepts(entry: Entry, place: 'hours' | 'whole' | 'month'): boolean {
	const { kind, hours, item } = entry;
	if (kind === 'deadline') return item.type === 'task' && place === 'hours';
	if (kind === 'task') {
		if (item.status === 'skipped') return false;
		// Only an occurrence can be on a day without hours. A one-off task has a due date for that.
		return place !== 'whole' || item.occurrenceDate !== null;
	}
	return place === 'month' || (place === 'hours') === (hours !== null);
}

/** Only works for what the place accepts. */
export function moveEntry(entry: Entry, slot: Slot): Change {
	if (entry.kind === 'event') return moveEvent(entry.item, slot, entry.hours);
	if (entry.kind === 'deadline') return moveDueTask(entry.id, slot);
	const { id, occurrenceDate, date, startTime, endTime, moved } = entry.item;
	const plan = startTime !== null && endTime !== null ? { date, startTime, endTime } : null;
	if (occurrenceDate === null) return moveTask({ id, plan }, slot);
	const before = plan ?? (moved ? { date } : null);
	const withoutHours = slot.start === null || (slot.start === undefined && !plan);
	return {
		save: () =>
			planOccurrence(id, occurrenceDate, withoutHours ? { date: slot.date } : planAt(plan, slot)),
		undo: () => planOccurrence(id, occurrenceDate, before),
		single: true
	};
}

/** For a task that is not in the calendar yet, or whose plan is over. */
export function moveTask({ id, plan = null }: Pick<Task, 'id' | 'plan'>, slot: Slot): Change {
	return {
		save: () => patchTask(id, { plan: planAt(plan, slot) }),
		undo: () => patchTask(id, { plan }),
		single: false
	};
}

/** The due date says nothing about a plan, which may be on a day that is not on screen. */
function moveDueTask(id: string, slot: Slot): Change {
	let before: TaskPlan | null = null;
	return {
		save: async () => {
			before = (await getTask(id)).plan ?? null;
			return patchTask(id, { plan: planAt(before, slot) });
		},
		undo: () => patchTask(id, { plan: before }),
		single: false
	};
}

function planAt(plan: TaskPlan | null, { date, start, end }: Slot): TaskPlan {
	const from = start ?? (plan ? minutesInto(plan.startTime) : 0);
	const to = end ?? from + (plan ? lengthOf(plan) : NEW_LENGTH);
	const day = addDays(date, Math.floor(from / DAY));
	return { date: day, startTime: clockAt(from), endTime: clockAt(to) };
}

const lengthOf = ({ startTime, endTime }: TaskPlan) =>
	(minutesInto(endTime) - minutesInto(startTime) + DAY) % DAY || DAY;

function moveEvent(item: CalendarEventItem, slot: Slot, hours: Entry['hours']): Change {
	const { id, occurrenceDate, moved, startDate, endDate, startTime, endTime } = item;
	const before = item.allDay ? { startDate, endDate } : { startDate, startTime, endDate, endTime };
	const after = () => {
		if (!hours) {
			return { startDate: slot.date, endDate: addDays(slot.date, daysBetween(startDate, endDate)) };
		}
		const start = slot.start ?? hours.start;
		return timesOf({ date: slot.date, start, end: slot.end ?? start + hours.end - hours.start });
	};
	if (occurrenceDate === null) {
		return {
			save: () => patchEvent(id, after()),
			undo: () => patchEvent(id, before),
			single: false
		};
	}
	let previousMove: PatchEventOccurrenceInput['move'] = null;
	return {
		save: async () => {
			if (moved) {
				const event = await getEvent(id);
				const move = event.changes.find((change) => change.occurrenceDate === occurrenceDate)?.move;
				// The grid shows adjusted clock times. Undo needs the stored wall times.
				previousMove = move
					? {
							startDate: move.startDate,
							startTime: move.startTime,
							endDate: move.endDate,
							endTime: move.endTime
						}
					: null;
			}
			return patchEventOccurrence(id, occurrenceDate, { move: after() });
		},
		undo: () => patchEventOccurrence(id, occurrenceDate, { move: previousMove }),
		single: true
	};
}

/** The new end of something with hours, in minutes after 03:00 of its first day. */
export function resized({ kind, firstDay, hours }: Entry, day: string, minute: number): number {
	const start = hours?.start ?? 0;
	const end = Math.max(start + SNAP, daysBetween(firstDay, day) * DAY + minute);
	return kind === 'task' ? Math.min(end, start + DAY - SNAP) : end;
}
