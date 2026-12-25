import { it, expect } from 'vitest';
import { changes, insertLink } from './form';

it('only submits changed fields, including a cleared body', () => {
	const note = { title: 'A', body: 'B' };
	expect(changes(note, { ...note })).toEqual({});
	expect(changes(note, { ...note, body: '' })).toEqual({ body: '' });
	expect(changes(note, { ...note, title: 'C' })).toEqual({ title: 'C' });
});

it('links the selection and retains the surrounding text and caret', () => {
	const id = '01900000-0000-7000-8000-0000000000a1';
	const link = '[[task:' + id + '|a(b)]]';
	expect(insertLink('1a[b]2', 1, 5, { type: 'task', id, title: 'Task' })).toEqual({
		body: '1' + link + '2',
		caret: 1 + link.length
	});
});
