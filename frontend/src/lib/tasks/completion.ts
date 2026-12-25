import { patchTask, setOccurrenceStatus } from '#lib/api/tasks.js';
import type { DayItem } from './day';

/** Completes this very row, also when the row shows something else by the time of an undo. */
export function completion({ task: { id }, occurrenceDate, status }: DayItem) {
	const save = (completed: boolean): Promise<unknown> =>
		occurrenceDate === null
			? patchTask(id, { completed })
			: setOccurrenceStatus(id, occurrenceDate, completed ? 'done' : 'open');
	const undo = (): Promise<unknown> =>
		occurrenceDate !== null && status === 'skipped'
			? setOccurrenceStatus(id, occurrenceDate, status)
			: save(false);
	return { save, undo };
}
