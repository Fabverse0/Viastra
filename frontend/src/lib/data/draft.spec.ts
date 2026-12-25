import { describe, expect, it, vi } from 'vitest';
import { Draft } from './draft.svelte';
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
});
