import { render } from 'svelte/server';
import { expect, it } from 'vitest';
import Backup from './Backup.svelte';

const show = (restored: boolean) =>
	render(Backup, {
		props: { restored, canRestore: () => true, onrestored: () => Promise.resolve() }
	}).body;

it('says what a copy leaves out, before anybody relies on it', () => {
	const body = show(false);
	for (const missing of ['GitHub', 'WakaTime', 'Obsidian', 'token AI', 'usulan', 'notifikasi']) {
		expect(body).toContain(missing);
	}
	expect(body).toContain('sebelum menulis atau menyambungkan apa pun');
	expect(body).not.toContain('diatur lagi');
});

it('says what to set up again after a restore', () => {
	expect(show(true)).toContain('diatur lagi');
});
