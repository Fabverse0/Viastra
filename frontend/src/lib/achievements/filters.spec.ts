import { expect, it } from 'vitest';
import { filterQuery, filterSearch, noFilters, readFilters, yearOptions } from './filters';

const area = '01900000-0000-7000-8000-0000000000a1';
const read = (search: string) => readFilters(new URLSearchParams(search));

it('survives a round trip through the address', () => {
	const filters = { year: '2026', area, view: 'no-cv' } as const;
	expect(filterSearch(filters)).toBe(`?year=2026&area=${area}&view=no-cv`);
	expect(read(filterSearch(filters))).toEqual(filters);
	expect(filterSearch(noFilters)).toBe('');
	expect(read('')).toEqual(noFilters);
});

it('ignores what it does not know', () => {
	expect(read('year=20x6&area=karier&view=toString')).toEqual(noFilters);
	expect(read('year=0000')).toEqual(noFilters);
});

it('asks the server for what is still missing', () => {
	expect(filterQuery(noFilters)).toEqual({});
	expect(filterQuery({ ...noFilters, year: '2026', area })).toEqual({ year: 2026, areaId: area });
	expect(filterQuery({ ...noFilters, view: 'no-cv' })).toEqual({ inCv: false });
	expect(filterQuery({ ...noFilters, view: 'no-portfolio' })).toEqual({ inPortfolio: false });
	expect(filterQuery({ ...noFilters, view: 'not-posted' })).toEqual({ posted: false });
	expect(filterQuery({ ...noFilters, view: 'archived' })).toEqual({ archived: true });
});

it('offers the last ten years, and older ones that are known', () => {
	expect(yearOptions('2027', [])).toEqual(
		Array.from({ length: 10 }, (_, back) => String(2027 - back))
	);
	const years = yearOptions('2027', ['2009', '2026', '', '2009']);
	expect(years).toHaveLength(11);
	expect(years.at(-1)).toBe('2009');
	expect(yearOptions('2026', ['2028'])[0]).toBe('2028');
});
