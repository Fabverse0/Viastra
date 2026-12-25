import type { Draft } from '#lib/data/draft.svelte.js';
import type { Fields } from './form';

/**
 * Remembers what each edit was typed over. The draft moves on to the newest version by itself, so
 * it cannot tell afterwards that another device changed a field that is being typed in.
 */
export function trackTyping(
	draft: Pick<Draft<Fields, Fields, Partial<Fields>>, 'form' | 'stored' | 'changes'>
) {
	const over: Partial<Fields> = $state({});
	return {
		type(field: keyof Fields, value: string) {
			if (draft.changes[field] === undefined) over[field] = draft.stored[field];
			draft.form[field] = value;
		},
		/** Whether saving would replace what was written elsewhere. */
		overwrites(latest: Fields) {
			return (['title', 'body'] as const).some(
				(field) => draft.changes[field] !== undefined && latest[field] !== over[field]
			);
		}
	};
}
