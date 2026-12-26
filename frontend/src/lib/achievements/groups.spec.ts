import { expect, it } from 'vitest';
import { groupByYear } from './groups';

it('puts achievements under their year, in the order of the list', () => {
	const items = ['2027-01-02', '2026-12-31', '2026-01-01', '2024-05-05'].map((date) => ({ date }));
	expect(groupByYear(items)).toEqual([
		{ year: '2027', items: [items[0]] },
		{ year: '2026', items: [items[1], items[2]] },
		{ year: '2024', items: [items[3]] }
	]);
	expect(groupByYear([])).toEqual([]);
});
