import { render } from 'svelte/server';
import { expect, it } from 'vitest';
import type { ItemLinks } from '#lib/api/links.js';
import NoteLinks from './NoteLinks.svelte';

const id = '01900000-0000-7000-8000-000000000001';
const event = {
	type: 'event',
	id,
	title: 'Kelas basis data',
	date: '2027-01-04',
	kind: null,
	goalId: null,
	archived: false
};

it('shows a linked event by its name and opens it in the calendar', () => {
	const data = {
		links: { items: [event], hasMore: false },
		backlinks: { items: [], hasMore: false }
	} as ItemLinks;
	const { body } = render(NoteLinks, { props: { data } });
	expect(body).toContain('Kelas basis data');
	expect(body).toContain('Kegiatan');
	expect(body).toContain(`href="/calendar?event=${id}"`);
});
