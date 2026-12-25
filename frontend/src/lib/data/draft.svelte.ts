import { untrack } from 'svelte';
import type { Action } from './resource.svelte';

/** A form for stored data, with the changes that were made in it. */
export class Draft<Stored, Form extends object, Changes extends object> {
	form = $state() as Form;
	/** What changes are measured against, so that a field changed elsewhere is not set back. */
	stored = $state.raw() as Stored;
	/** The form before anything was typed. */
	#untouched: Form;
	readonly #read: (stored: Stored) => Form;
	readonly changes: Changes;
	readonly changed: boolean;

	constructor(
		stored: Stored,
		read: (stored: Stored) => Form,
		compare: (stored: Stored, form: Form) => Changes
	) {
		this.#read = read;
		this.changes = $derived(compare(this.stored, this.form));
		this.changed = $derived(Object.keys(this.changes).length > 0);
		this.stored = stored;
		this.#untouched = read(stored);
		this.form = read(stored);
	}

	/** Takes over data from elsewhere, except in the fields that were touched. */
	follow(stored: Stored) {
		if (stored !== this.stored) this.#load(stored, this.#untouched);
	}

	/** Sends the changes and continues from the answer. Keeps what is typed meanwhile. */
	save(action: Action, send: (changes: Changes) => Promise<Stored>): Promise<boolean> {
		return action.run(async () => {
			const sent = $state.snapshot(this.form) as Form;
			this.#load(await send(this.changes), sent);
		});
	}

	/** Keeps the fields that are no longer as they were in `before`. */
	#load(stored: Stored, before: Form) {
		const form = this.#read(stored);
		for (const field of Object.keys(form) as (keyof Form)[]) {
			const value = $state.snapshot(this.form[field]) as Form[keyof Form];
			if (JSON.stringify(value) !== JSON.stringify(before[field])) form[field] = value;
		}
		this.stored = stored;
		this.#untouched = this.#read(stored);
		this.form = form;
	}
}

/** Edits data that may change elsewhere at any time. Call it while a component starts. */
export function useDraft<Stored, Form extends object, Changes extends object>(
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
