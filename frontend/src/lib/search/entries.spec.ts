import { describe, expect, it } from 'vitest';
import type { SearchResult, SearchType } from '#lib/api/search.js';
import type { Task } from '#lib/api/tasks.js';
import { attentionEntries, searchable, searchEntry } from './entries';

const result = (type: SearchType, changes: Partial<SearchResult> = {}) =>
	({
		id: 'x',
		type,
		title: 'Judul',
		snippet: 'potongan',
		date: '2027-01-04',
		kind: null,
		goalId: 'g',
		completed: false,
		...changes
	}) as SearchResult;

describe('searchEntry', () => {
	it.each([
		['task', '/tasks/x'],
		['goal', '/goals/x'],
		['milestone', '/goals/g'],
		['note', '/notes/x'],
		['inbox_item', '/inbox'],
		['daily_log', '/log/2027-01-04']
	] as const)('opens the page of a %s', (type, path) => {
		expect(searchEntry(result(type))?.href).toBe(path);
	});

	it('opens a sorted inbox item where it is listed', () => {
		expect(searchEntry(result('inbox_item', { completed: true }))?.href).toBe(
			'/inbox?view=processed'
		);
	});

	it('shows the text itself for results without a title', () => {
		expect(searchEntry(result('inbox_item', { title: null }))?.title).toBe('potongan');
		expect(searchEntry(result('daily_log', { title: null }))?.title).toBe('potongan');
	});

	it('only asks for types that can be opened', () => {
		for (const type of searchable) expect(searchEntry(result(type))).toBeDefined();
		for (const type of ['review', 'achievement', 'affirmation', 'vision_item'] as const) {
			expect(searchEntry(result(type))).toBeUndefined();
		}
	});
});

describe('attentionEntries', () => {
	const base = { date: '2027-01-04', openToday: 0, late: [], inbox: 0, inboxMore: false };

	it('is empty when nothing needs attention', () => {
		expect(attentionEntries(base)).toEqual([]);
	});

	it('names late tasks before the Inbox', () => {
		const late = [{ id: 'a', title: 'Bayar kos', dueDate: '2027-01-01' } as Task];
		const entries = attentionEntries({ ...base, late, inbox: 100, inboxMore: true });
		expect(entries.map(({ href }) => href)).toEqual(['/tasks/a', '/inbox']);
		expect(entries[0].late).toBe(true);
		expect(entries[1].detail).toContain('100+');
	});
});
