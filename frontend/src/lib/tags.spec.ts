import { expect, it } from 'vitest';
import { parseTags } from './tags';

it.each([
	['', []],
	[' , ,', []],
	['capek', ['capek']],
	[' capek ,  senang sekali,', ['capek', 'senang sekali']],
	['Capek, capek, CAPEK', ['Capek']]
])('reads %j', (text, tags) => {
	expect(parseTags(text)).toEqual(tags);
});
