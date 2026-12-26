import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { patchTask, setOccurrenceStatus } from '#lib/api/tasks.js';
import { refreshAll } from '#lib/data/resource.svelte.js';
import { noteSignedOut } from '#lib/data/session.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { toast } from '#lib/ui/toast.svelte.js';
import { isDone, type Entry } from './entries';
import { calendarError } from './errors';

type Tickable = Exclude<Entry, { kind: 'event' }>;

/** Ticks tasks from the calendar, the way the page Tugas does. */
export class Ticks {
	/** What was just chosen, until the data on screen agrees. */
	#chosen = new SvelteMap<string, boolean>();
	#pending = new SvelteSet<string>();

	isDone = (entry: Entry): boolean => this.#chosen.get(entry.key) ?? isDone(entry);

	/** An occurrence can be done from its own day on. */
	canTick = (entry: Entry, today: string): entry is Tickable => {
		if (entry.kind === 'event') return false;
		if (entry.kind === 'deadline') return entry.item.type === 'task';
		const { status, occurrenceDate } = entry.item;
		return status !== 'skipped' && (occurrenceDate === null || entry.firstDay <= today);
	};

	set = async (entry: Tickable, done: boolean): Promise<void> => {
		const { key, title } = entry;
		if (this.#pending.has(key)) return;
		this.#pending.add(key);
		this.#chosen.set(key, done);
		try {
			await save(entry, done);
			toast.show({
				text: done ? m.task_done({ title }) : m.calendar_reopen({ title }),
				undo: async () => {
					await save(entry, !done);
					await refreshAll();
				}
			});
		} catch (error) {
			noteSignedOut(error);
			toast.show({ text: calendarError(error) });
		}
		// Also after a failure: a request that timed out may still have been carried out.
		await refreshAll();
		this.#chosen.delete(key);
		this.#pending.delete(key);
	};
}

function save({ id, item }: Tickable, done: boolean): Promise<unknown> {
	const date = 'occurrenceDate' in item ? item.occurrenceDate : null;
	return date === null
		? patchTask(id, { completed: done })
		: setOccurrenceStatus(id, date, done ? 'done' : 'open');
}
