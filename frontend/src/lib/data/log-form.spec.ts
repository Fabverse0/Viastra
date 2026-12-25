import { describe, expect, it } from 'vitest';
import type { DailyLog } from '#lib/api/dailylog.js';
import { Draft } from './draft.svelte';
import { logChanges, logForm } from './log-form';
import { Action } from './resource.svelte';

const log: DailyLog = {
	id: 'log',
	date: '2027-01-04',
	mood: 3,
	moodTags: ['capek'],
	note: 'lama',
	gratitude: '',
	updatedAt: ''
};
const start = (stored = log) => new Draft(stored, logForm, logChanges);

describe('the log draft', () => {
	it('sends only what was changed', () => {
		const draft = start();
		draft.form.mood = null;
		draft.form.tags = 'capek, senang';
		expect(draft.changes).toEqual({ mood: null, moodTags: ['capek', 'senang'] });
	});

	it('does not count text that was changed back', () => {
		const draft = start();
		draft.form.note = 'baru';
		draft.form.note = 'lama';
		expect(draft.changed).toBe(false);
	});

	it('does not count a comma that adds no tag', () => {
		const draft = start();
		draft.form.tags = 'capek, ';
		expect(draft.changed).toBe(false);
	});

	it('leaves a stored tag with a comma alone', () => {
		expect(start({ ...log, moodTags: ['capek, sedih'] }).changed).toBe(false);
	});

	it('continues from the answer, also when loading the page again fails', async () => {
		const draft = start();
		draft.form.note = 'baru';
		await draft.save(new Action(), () => Promise.resolve({ ...log, note: 'baru' }));
		expect(draft.form.note).toBe('baru');
		draft.form.note = 'baru sekali';
		expect(draft.changes).toEqual({ note: 'baru sekali' });
	});
});
