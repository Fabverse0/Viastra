import { onDestroy, untrack } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import type { Action } from './resource.svelte';
import { session } from './session.svelte';

const KEEP_MS = 400;

/** Values as text, to see whether two of them are the same. */
const textOf = (value: unknown): string => JSON.stringify(value) ?? '';
const textsOf = (form: unknown) =>
	new SvelteMap(Object.entries(form as object).map(([field, value]) => [field, textOf(value)]));

/** What was typed, and the stored text that it was typed over. */
export type Kept = { fields: Record<string, unknown>; over: Record<string, string> };

/** Holds a draft outside of the page. Reading and writing never fail. */
export type DraftStore = {
	read: () => Kept | undefined;
	/** Undefined when nothing is left to keep. */
	write: (kept: Kept | undefined) => void;
};

export type SaveOptions<Stored> = {
	/** Asks for the newest version first, because this page may not have heard of a change yet. */
	fresh?: () => Promise<Stored>;
	/** Called as soon as the server has it, before the rest of the page is loaded again. */
	saved?: () => void;
};

/** A form for stored data, with the changes that were made in it. */
export class Draft<Stored, Form, Changes extends object> {
	form = $state() as Form;
	/** What changes are measured against, so that a field changed elsewhere is not set back. */
	stored = $state.raw() as Stored;
	/** The stored text of each field when typing in it began, and the newest for the others. */
	#over = $state.raw(new SvelteMap<string, string>());
	readonly #read: (stored: Stored) => Form;
	readonly changes: Changes;
	readonly changed: boolean;
	/** Fields that were typed in and also changed elsewhere. Saving replaces the other version. */
	readonly conflicts: (keyof Form & string)[];
	/** What has to survive when the page goes away. */
	readonly kept: Kept | undefined;
	/** Whether the text comes from an earlier visit. */
	restored = $state(false);

	constructor(
		stored: Stored,
		read: (stored: Stored) => Form,
		compare: (stored: Stored, form: Form) => Changes,
		store?: DraftStore
	) {
		this.#read = read;
		this.changes = $derived(compare(this.stored, this.form));
		this.changed = $derived(Object.keys(this.changes).length > 0);
		this.conflicts = $derived(this.#findConflicts());
		this.kept = $derived(this.#keep());
		this.stored = stored;
		this.form = read(stored);
		this.#over = textsOf(this.form);
		const kept = store?.read();
		if (kept) this.restored = this.#restore(kept);
	}

	/** Takes over data from elsewhere, except in the fields that were touched. */
	follow(stored: Stored) {
		if (stored === this.stored) return;
		const touched = this.#touched();
		this.#load(stored, touched, touched);
	}

	/**
	 * Sends the changes and continues from the answer. Keeps what is typed meanwhile. When something
	 * else turns out to be stored in a field, it only shows that. Saving once more replaces it.
	 */
	async save(
		action: Action,
		send: (changes: Changes) => Promise<Stored>,
		{ fresh, saved }: SaveOptions<Stored> = {}
	): Promise<boolean> {
		const shown = this.#describeConflicts();
		let sent = false;
		const succeeded = await action.run(
			async () => {
				if (fresh) this.follow(await fresh());
				if (this.#describeConflicts() !== shown) return;
				sent = true;
				// The other device may have saved the same.
				if (!this.changed) return;
				const before = textsOf(this.form);
				const touched = this.#touched();
				const answer = await send(this.changes);
				const typed = [...textsOf(this.form)].filter(([field, text]) => text !== before.get(field));
				const fields = typed.map(([field]) => field);
				// What was sent is stored now, so more text in such a field was typed over that.
				this.#load(
					answer,
					fields,
					fields.filter((field) => !touched.includes(field))
				);
			},
			() => {
				if (!sent) return;
				if (!this.changed) this.restored = false;
				saved?.();
			}
		);
		return succeeded && sent;
	}

	/** The version of a field that is stored now. */
	other<Field extends keyof Form>(field: Field): Form[Field] {
		return this.#read(this.stored)[field];
	}

	/** Gives up what was typed in a field for the version that is stored now. */
	takeOther(field: keyof Form & string) {
		this.form[field] = this.other(field);
		this.#over = new SvelteMap(this.#over).set(field, textOf(this.form[field]));
	}

	/** Gives up everything that was typed. Returns a function that brings it back. */
	discard(): () => void {
		const { kept } = this;
		this.#load(this.stored, [], []);
		this.restored = false;
		return () => {
			if (kept) this.#restore(kept);
		};
	}

	#touched(): string[] {
		return [...textsOf(this.form)]
			.filter(([field, text]) => text !== this.#over.get(field))
			.map(([field]) => field);
	}

	#findConflicts() {
		const typed = textsOf(this.form);
		return [...textsOf(this.#read(this.stored))]
			.filter(([field, text]) => text !== this.#over.get(field) && text !== typed.get(field))
			.map(([field]) => field as keyof Form & string);
	}

	#describeConflicts() {
		return textOf(this.conflicts.map((field) => [field, this.other(field)]));
	}

	#keep(): Kept | undefined {
		const latest = textsOf(this.#read(this.stored));
		const typed = textsOf(this.form);
		const fields = this.#touched().filter((field) => typed.get(field) !== latest.get(field));
		if (fields.length === 0) return undefined;
		const form = $state.snapshot(this.form) as Record<string, unknown>;
		return {
			fields: Object.fromEntries(fields.map((field) => [field, form[field]])),
			over: Object.fromEntries(fields.map((field) => [field, this.#over.get(field) ?? '']))
		};
	}

	#restore({ fields, over }: Kept): boolean {
		const form = { ...(this.form as Record<string, unknown>) };
		const next = new SvelteMap(this.#over);
		let restored = false;
		for (const [field, value] of Object.entries(fields)) {
			// An older version of the app may have written it.
			if (!(field in form) || !isSameKind(value, form[field]) || over[field] === undefined)
				continue;
			if (textOf(value) === textOf(form[field])) continue;
			form[field] = value;
			next.set(field, over[field]);
			restored = true;
		}
		this.form = form as Form;
		this.#over = next;
		return restored;
	}

	/** Keeps the value of some fields, and for some of those also what they were typed over. */
	#load(stored: Stored, keepValue: string[], keepOver: string[]) {
		const form = this.#read(stored);
		const over = textsOf(form);
		const typed = this.form as Record<string, unknown>;
		const values = Object.fromEntries(keepValue.map((field) => [field, typed[field]]));
		for (const field of keepOver) over.set(field, this.#over.get(field) ?? '');
		this.stored = stored;
		this.#over = over;
		this.form = { ...form, ...values };
	}
}

const isSameKind = (one: unknown, other: unknown) =>
	one === null || other === null || typeof one === typeof other;

/**
 * Edits data that may change elsewhere at any time. Call it while a component starts. With a store,
 * what was typed survives when the phone removes the page, but not when someone chooses to leave it.
 */
export function useDraft<Stored, Form, Changes extends object>(
	stored: () => Stored,
	read: (stored: Stored) => Form,
	compare: (stored: Stored, form: Form) => Changes,
	store?: DraftStore
): Draft<Stored, Form, Changes> {
	const draft = new Draft(untrack(stored), read, compare, store);
	$effect(() => {
		const latest = stored();
		untrack(() => draft.follow(latest));
	});
	if (store) keepWhileTyping(draft, store);
	return draft;
}

function keepWhileTyping(draft: { readonly kept: Kept | undefined }, store: DraftStore) {
	// Nothing is written without a session. What was there stays for the same person.
	const write = () => {
		if (!session.ended) store.write(draft.kept);
	};
	$effect(() => {
		if (session.ended) return;
		if (draft.kept === undefined) return store.write(undefined);
		const timer = setTimeout(write, KEEP_MS);
		return () => clearTimeout(timer);
	});
	$effect(() => {
		// The last moment that a phone tells about before it may remove the page.
		const leave = () => {
			if (document.visibilityState === 'hidden') write();
		};
		document.addEventListener('visibilitychange', leave);
		window.addEventListener('pagehide', write);
		return () => {
			document.removeEventListener('visibilitychange', leave);
			window.removeEventListener('pagehide', write);
		};
	});
	onDestroy(() => {
		if (!session.ended) store.write(undefined);
	});
}
