import { untrack } from 'svelte';
import type { Action } from './resource.svelte';

/** A form for stored data, with the changes that were made in it. */
export class Draft<Stored, Form, Changes extends object> {
	form = $state() as Form;
	/** What the form started from, so that a field changed elsewhere meanwhile is not set back. */
	#original = $state.raw() as Stored;
	readonly #read: (stored: Stored) => Form;
	readonly changes: Changes;
	readonly changed: boolean;

	constructor(
		stored: Stored,
		read: (stored: Stored) => Form,
		compare: (stored: Stored, form: Form) => Changes
	) {
		this.#read = read;
		this.changes = $derived(compare(this.#original, this.form));
		this.changed = $derived(Object.keys(this.changes).length > 0);
		this.load(stored);
	}

	load(stored: Stored) {
		this.#original = stored;
		this.form = this.#read(stored);
	}

	/** Takes over data from elsewhere, unless something was typed. */
	follow(stored: Stored) {
		if (stored !== this.#original && !this.changed) this.load(stored);
	}

	/** Sends the changes and continues from the answer. */
	save(action: Action, send: (changes: Changes) => Promise<Stored>): Promise<boolean> {
		return action.run(async () => this.load(await send(this.changes)));
	}
}

/** Edits data that may change elsewhere at any time. Call it while a component starts. */
export function useDraft<Stored, Form, Changes extends object>(
	stored: () => Stored,
	read: (stored: Stored) => Form,
	compare: (stored: Stored, form: Form) => Changes
): Draft<Stored, Form, Changes> {
	const draft = new Draft(untrack(stored), read, compare);
	$effect(() => {
		const latest = stored();
		untrack(() => draft.follow(latest));
	});
	return draft;
}
