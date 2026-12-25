import { describe, expect, it } from 'vitest';
import { splitThought } from './inbox';

describe('splitThought', () => {
	it('uses a short thought as the title only', () => {
		expect(splitThought('  Cari komunitas lari ')).toEqual({
			title: 'Cari komunitas lari',
			content: ''
		});
	});

	it('uses the first line with text as the title and the rest as the content', () => {
		expect(splitThought('\n\nIde aplikasi\r\n\r\n- satu\n- dua\n')).toEqual({
			title: 'Ide aplikasi',
			content: '- satu\n- dua'
		});
	});

	it('keeps all of a long first line in the content and cuts the title between words', () => {
		const long = 'kata '.repeat(60).trim();
		const { title, content } = splitThought(long);
		expect(title.length).toBeLessThanOrEqual(200);
		expect(title.endsWith('kata')).toBe(true);
		expect(content).toBe(long);
	});

	it('counts characters like the backend and never splits an emoji', () => {
		const { title } = splitThought('😀'.repeat(300));
		expect([...title]).toHaveLength(200);
		expect(title.isWellFormed()).toBe(true);
		expect(splitThought('😀'.repeat(200)).content).toBe('');
	});

	it('turns tabs in the title into spaces, because the backend wants one plain line', () => {
		expect(splitThought('satu\tdua').title).toBe('satu dua');
	});
});
