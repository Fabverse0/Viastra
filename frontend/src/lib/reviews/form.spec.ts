import { describe, expect, it } from 'vitest';
import { oneLine, reviewChanges, reviewForm, reviewState } from './form';

const stored = { content: 'Minggu yang padat', nextFocus: 'Tidur cukup', completedAt: null };

describe('reviewChanges', () => {
	it('sends only what differs', () => {
		expect(reviewChanges(stored, reviewForm(stored))).toEqual({});
		expect(reviewChanges(stored, { ...reviewForm(stored), content: '' })).toEqual({ content: '' });
	});

	it('ignores space around the focus, which the backend removes', () => {
		expect(reviewChanges(stored, { ...reviewForm(stored), nextFocus: ' Tidur cukup ' })).toEqual(
			{}
		);
		expect(reviewChanges(stored, { ...reviewForm(stored), nextFocus: ' Lari ' })).toEqual({
			nextFocus: 'Lari'
		});
	});
});

it('keeps a focus on one line', () => {
	expect(oneLine('Tidur\r\ncukup\tya')).toBe('Tidur cukup ya');
	expect(oneLine('Tidur ')).toBe('Tidur ');
	// What a word processor or a PDF leaves in copied text, and the backend refuses.
	expect(oneLine('Tidur\u000bcukup\u2028ya\u0000')).toBe('Tidur cukup ya ');
});

describe('reviewState', () => {
	it.each([
		[{ content: '', nextFocus: '', completedAt: null }, 'empty'],
		[{ content: ' \n', nextFocus: '', completedAt: null }, 'empty'],
		[{ content: 'a', nextFocus: '', completedAt: null }, 'started'],
		[{ content: '', nextFocus: 'a', completedAt: null }, 'started'],
		[{ content: '', nextFocus: '', completedAt: '2026-12-27T12:00:00Z' }, 'done']
	] as const)('%o is %s', (review, expected) => {
		expect(reviewState(review)).toBe(expected);
	});
});
