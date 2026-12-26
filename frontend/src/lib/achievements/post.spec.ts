import { expect, it, vi } from 'vitest';
import { copyText, plainBlocks, postText } from './post';

const id = '01900000-0000-7000-8000-0000000000a1';

it('keeps paragraphs and lists, without the marks', () => {
	const source = `## Yang dikerjakan\n\nMembuat **API** dengan [Go](https://go.dev).\nBaris kedua\n\n- Test\n- Rilis\n  - Docker\n\n1. Satu\n2. Dua\n\n> Kutipan\n\n---\n\nSelesai [[goal:${id}|Belajar Go]]`;
	expect(plainBlocks(source)).toBe(
		'Yang dikerjakan\n\nMembuat API dengan Go.\nBaris kedua\n\n- Test\n- Rilis\n  - Docker\n\n1. Satu\n2. Dua\n\nKutipan\n\nSelesai Belajar Go'
	);
});

it('keeps code and tables readable', () => {
	expect(plainBlocks('```\na\n  b\n```')).toBe('a\n  b');
	expect(plainBlocks('| a | b |\n|---|---|\n| c | d |')).toBe('a, b\nc, d');
	expect(plainBlocks('')).toBe('');
});

it('writes only what is stored', () => {
	expect(postText({ title: 'Juara dua', description: '', evidence: [] })).toBe('Juara dua');
	expect(
		postText({
			title: 'Juara dua',
			description: 'Lomba *web*.',
			evidence: [
				{ label: 'Sertifikat', url: 'https://a.test/s' },
				{ label: 'b.test', url: 'https://b.test' }
			]
		})
	).toBe('Juara dua\n\nLomba web.\n\nSertifikat: https://a.test/s\nhttps://b.test');
});

it('copies with the clipboard, or selects the text when that is refused', async () => {
	const field = { focus: vi.fn(), select: vi.fn() };
	const writeText = vi.fn().mockResolvedValue(undefined);
	const command = vi.fn().mockReturnValue(false);
	expect(await copyText('a', field, { clipboard: { writeText }, command })).toBe(true);
	expect(writeText).toHaveBeenCalledWith('a');
	expect(field.select).not.toHaveBeenCalled();

	writeText.mockRejectedValue(new DOMException('no', 'NotAllowedError'));
	expect(await copyText('a', field, { clipboard: { writeText }, command })).toBe(false);
	expect(field.select).toHaveBeenCalledOnce();

	command.mockReturnValue(true);
	expect(await copyText('a', field, { clipboard: undefined, command })).toBe(true);
	command.mockImplementation(() => {
		throw new Error('gone');
	});
	expect(await copyText('a', field, { clipboard: undefined, command })).toBe(false);
});
