import { expect, it } from 'vitest';
import { plainText } from './plain';

const id = '01900000-0000-7000-8000-0000000000a1';

it('reads Markdown as the words it shows', () => {
	const source = `## Catatan sore\n\nJalur **timur** lebih [teduh](https://a.test).\n\n- Bawa \`botol\`\n- [ ] [[goal:${id}|Riset]]\n\n> kutip\n\n| a | b |\n|---|---|\n| c | d |`;
	expect(plainText(source)).toBe(
		'Catatan sore Jalur timur lebih teduh. Bawa botol Riset kutip a b c d'
	);
});

it('keeps what is not Markdown, and what was cut off halfway', () => {
	expect(plainText('2 * 3 = 6 #tag a-b')).toBe('2 * 3 = 6 #tag a-b');
	expect(plainText('Mulai **tebal')).toBe('Mulai **tebal');
	expect(plainText('```\nkode')).toBe('kode');
	expect(plainText('<b>x</b>')).toBe('<b>x</b>');
	expect(plainText(`[[note:${id}]] sisa`)).toBe('sisa');
});
