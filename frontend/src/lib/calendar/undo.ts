import { refreshAll } from '#lib/data/resource.svelte.js';
import { toast } from '#lib/ui/toast.svelte.js';
import { calendarError } from './errors';

/** A message that can take a change back, and says in the words of the calendar when it cannot. */
export function showUndo(text: string, undo: () => Promise<unknown>): void {
	toast.show({
		text,
		undo: async () => {
			try {
				await undo();
			} catch (error) {
				toast.show({ text: calendarError(error) });
			}
			await refreshAll();
		}
	});
}
