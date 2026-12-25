import { describe, expect, it, vi } from 'vitest';
import { Draft, type DraftStore, type Kept } from './draft.svelte';
import { Action } from './resource.svelte';

type Item = { title: string; notes: string };

const compare = (item: Item, form: Item) => ({
	...(form.title !== item.title && { title: form.title }),
	...(form.notes !== item.notes && { notes: form.notes })
});
const start = () => new Draft({ title: 'a', notes: '' }, (item: Item) => ({ ...item }), compare);

describe('Draft', () => {
	it('follows changes from elsewhere while nothing was typed', () => {
		const draft = start();
		draft.follow({ title: 'b', notes: 'x' });
		expect(draft.form).toEqual({ title: 'b', notes: 'x' });
		expect(draft.changed).toBe(false);
	});

	it('keeps typed text, and does not set back what changed elsewhere', () => {
		const draft = start();
		draft.form.title = 'typed';
		draft.follow({ title: 'a', notes: 'from my phone' });
		expect(draft.changes).toEqual({ title: 'typed' });
	});

	it('continues from the answer after saving', async () => {
		const draft = start();
		draft.form.title = 'typed';
		const send = vi.fn(() => Promise.resolve({ title: 'typed', notes: 'from my phone' }));
		expect(await draft.save(new Action(), send)).toBe(true);
		expect(send).toHaveBeenCalledWith({ title: 'typed' });
		expect(draft.form).toEqual({ title: 'typed', notes: 'from my phone' });
		expect(draft.changed).toBe(false);
	});

	it('keeps typed text when saving fails', async () => {
		const draft = start();
		draft.form.title = 'typed';
		expect(await draft.save(new Action(), () => Promise.reject(new Error('down')))).toBe(false);
		expect(draft.changes).toEqual({ title: 'typed' });
	});

	it('shows changes from elsewhere in the fields that were not touched', () => {
		const draft = start();
		draft.form.title = 'typed';
		draft.follow({ title: 'a', notes: 'from my phone' });
		expect(draft.form).toEqual({ title: 'typed', notes: 'from my phone' });
	});

	it('keeps what was typed while saving', async () => {
		const draft = start();
		draft.form.title = 'typed';
		await draft.save(new Action(), () => {
			draft.form.notes = 'typed meanwhile';
			return Promise.resolve({ title: 'typed', notes: '' });
		});
		expect(draft.changes).toEqual({ notes: 'typed meanwhile' });
	});
});

describe('a field that was also changed elsewhere', () => {
	it('is known, together with the other version', () => {
		const draft = start();
		draft.form.title = 'mine';
		draft.follow({ title: 'theirs', notes: 'x' });
		expect(draft.conflicts).toEqual(['title']);
		expect(draft.other('title')).toBe('theirs');
	});

	it('is still known after more changes, until the text is the same again', () => {
		const draft = start();
		draft.form.title = 'mine';
		draft.follow({ title: 'theirs', notes: '' });
		draft.follow({ title: 'theirs', notes: 'x' });
		expect(draft.conflicts).toEqual(['title']);
		draft.follow({ title: 'mine', notes: 'x' });
		expect(draft.conflicts).toEqual([]);
	});

	it('can be replaced by the other version', () => {
		const draft = start();
		draft.form.title = 'mine';
		draft.follow({ title: 'theirs', notes: '' });
		draft.takeOther('title');
		expect(draft.form.title).toBe('theirs');
		expect([draft.changed, draft.conflicts]).toEqual([false, []]);
	});

	it('is not saved before it was shown, and is saved after that', async () => {
		const draft = start();
		draft.form.title = 'mine';
		const send = vi.fn((changes: object) =>
			Promise.resolve({ title: 'theirs', notes: '', ...changes })
		);
		const saved = vi.fn();
		const fresh = () => Promise.resolve({ title: 'theirs', notes: '' });
		expect(await draft.save(new Action(), send, { fresh, saved })).toBe(false);
		expect(send).not.toHaveBeenCalled();
		expect(saved).not.toHaveBeenCalled();
		expect(draft.conflicts).toEqual(['title']);
		expect(await draft.save(new Action(), send, { fresh, saved })).toBe(true);
		expect(send).toHaveBeenCalledWith({ title: 'mine' });
		expect(saved).toHaveBeenCalledOnce();
		expect(draft.conflicts).toEqual([]);
	});

	it('is shown again when the other version changed once more', async () => {
		const draft = start();
		draft.form.title = 'mine';
		draft.follow({ title: 'theirs', notes: '' });
		const send = vi.fn(() => Promise.resolve({ title: 'mine', notes: '' }));
		const fresh = () => Promise.resolve({ title: 'theirs again', notes: '' });
		expect(await draft.save(new Action(), send, { fresh })).toBe(false);
		expect(send).not.toHaveBeenCalled();
	});

	it('is not confused with text that was typed while saving', async () => {
		const draft = start();
		draft.form.title = 'mine';
		await draft.save(new Action(), () => {
			draft.form.title = 'mine and more';
			return Promise.resolve({ title: 'mine', notes: '' });
		});
		expect(draft.changes).toEqual({ title: 'mine and more' });
		expect(draft.conflicts).toEqual([]);
	});
});

describe('a kept draft', () => {
	function kept(content?: Kept) {
		const store: DraftStore = { read: () => content, write: (next) => (content = next) };
		const open = (stored: Item) => new Draft(stored, (item: Item) => ({ ...item }), compare, store);
		return { open };
	}

	it('comes back with what was typed, and with the newest of the rest', () => {
		const first = start();
		first.form.title = 'typed';
		const draft = kept(first.kept).open({ title: 'a', notes: 'new' });
		expect(draft.form).toEqual({ title: 'typed', notes: 'new' });
		expect(draft.restored).toBe(true);
		expect(draft.conflicts).toEqual([]);
	});

	it('still knows what was changed elsewhere meanwhile', () => {
		const first = start();
		first.form.title = 'typed';
		expect(kept(first.kept).open({ title: 'theirs', notes: '' }).conflicts).toEqual(['title']);
	});

	it('is nothing when the text was saved after all', () => {
		const first = start();
		first.form.title = 'typed';
		expect(kept(first.kept).open({ title: 'typed', notes: '' }).restored).toBe(false);
	});

	it('ignores fields that the form does not have or that have another type', () => {
		const old = { fields: { title: 5, gone: 'x' }, over: { title: '"a"', gone: '""' } };
		const draft = kept(old).open({ title: 'a', notes: '' });
		expect([draft.form, draft.restored]).toEqual([{ title: 'a', notes: '' }, false]);
	});

	it('can be discarded, and brought back', () => {
		const first = start();
		first.form.title = 'typed';
		const draft = kept(first.kept).open({ title: 'a', notes: '' });
		const undo = draft.discard();
		expect([draft.form.title, draft.kept, draft.restored]).toEqual(['a', undefined, false]);
		undo();
		expect(draft.form.title).toBe('typed');
	});
});
