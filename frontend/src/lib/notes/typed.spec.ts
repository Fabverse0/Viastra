import { expect, it } from 'vitest';
import { Draft } from '#lib/data/draft.svelte.js';
import { Action } from '#lib/data/resource.svelte.js';
import { changes, type Fields } from './form';
import { trackTyping } from './typed.svelte';

function editor(stored: Fields) {
	const draft = new Draft(stored, ({ title, body }: Fields) => ({ title, body }), changes);
	return { draft, typing: trackTyping(draft) };
}
const note = { title: 'a', body: 'asli' };
const phone = { title: 'a', body: 'dari HP' };

it('notices that a typed field was changed on another device, until it is saved', async () => {
	const { draft, typing } = editor(note);
	typing.type('body', 'tulisanku');
	expect(typing.overwrites(note)).toBe(false);
	draft.follow(phone);
	typing.type('body', 'tulisanku lagi');
	expect(draft.form.body).toBe('tulisanku lagi');
	expect(typing.overwrites(phone)).toBe(true);
	const saved = { title: 'a', body: 'tulisanku lagi' };
	await draft.save(new Action(), () => Promise.resolve(saved));
	expect(typing.overwrites(saved)).toBe(false);
	typing.type('body', 'berikutnya');
	expect(typing.overwrites(saved)).toBe(false);
});

it('stays quiet when only another field changed elsewhere', () => {
	const { draft, typing } = editor(note);
	typing.type('title', 'judulku');
	draft.follow(phone);
	expect(draft.form).toEqual({ title: 'judulku', body: 'dari HP' });
	expect(typing.overwrites(phone)).toBe(false);
});

it('starts over after an edit that was taken back', () => {
	const { draft, typing } = editor(note);
	typing.type('body', 'x');
	typing.type('body', 'asli');
	draft.follow(phone);
	typing.type('body', 'baru');
	expect(typing.overwrites(phone)).toBe(false);
});
