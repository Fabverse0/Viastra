import { describe, expect, it } from 'vitest';
import { formatNumber, twoReadings, readNumber, wholePercent } from './numbers';

describe('formatNumber', () => {
	it('writes numbers the way each language does', () => {
		expect(formatNumber(1234.5, 'id')).toBe('1.234,5');
		expect(formatNumber(1234.5, 'en')).toBe('1,234.5');
	});

	it('keeps both decimals of a large amount', () => {
		expect(formatNumber(999999999999.99, 'en')).toBe('999,999,999,999.99');
		expect(formatNumber(999999999999.99, 'id')).toBe('999.999.999.999,99');
	});

	it('reads exact amounts from the API and sends the same amounts back', () => {
		const [large, trailingZero] = JSON.parse('[999999999999.99, 12.50]') as number[];
		expect(JSON.stringify([large, trailingZero])).toBe('[999999999999.99,12.5]');
		expect(formatNumber(trailingZero, 'id')).toBe('12,5');
		expect(formatNumber(trailingZero, 'en')).toBe('12.5');
	});
});

describe('readNumber', () => {
	const id = (text: string) => readNumber(text, undefined, 'id');
	const en = (text: string) => readNumber(text, undefined, 'en');

	it.each([
		['15.000', 15000],
		['15.000.000', 15000000],
		['1.500,25', 1500.25],
		['7,5', 7.5],
		['0,01', 0.01],
		['Rp 1.250.000', 1250000]
	])('reads %s in Indonesian', (text, value) => expect(id(text)).toBe(value));

	it.each([
		['15,000', 15000],
		['15,000,000', 15000000],
		['1,500.25', 1500.25],
		['7.5', 7.5],
		['0.01', 0.01]
	])('reads %s in English', (text, value) => expect(en(text)).toBe(value));

	it.each([
		['1500', 1500],
		['15000000', 15000000],
		['007', 7],
		// The other language, but it can only mean one thing.
		['7.5', 7.5],
		['7,5', 7.5],
		['15.000.000', 15000000],
		['15,000,000', 15000000],
		['1.500,25', 1500.25],
		['1,500.25', 1500.25],
		['999999999999.99', 999999999999.99]
	])('reads %s in both languages', (text, value) => {
		expect(id(text)).toBe(value);
		expect(en(text)).toBe(value);
	});

	it('does not choose when the separator of the other language could mean two things', () => {
		expect(id('1,500')).toBeUndefined();
		expect(en('1.500')).toBeUndefined();
		expect(twoReadings('1,500', 'id')).toEqual({ grouped: '1.500', decimal: '1,5' });
		expect(twoReadings('1.500', 'en')).toEqual({ grouped: '1,500', decimal: '1.5' });
		expect(twoReadings('12,000', 'id')).toEqual({ grouped: '12.000', decimal: '12' });
		expect(twoReadings('1.500', 'id')).toBeUndefined();
		expect(twoReadings('1,500,000', 'id')).toBeUndefined();
		expect(twoReadings('7.5', 'id')).toBeUndefined();
	});

	it.each([
		'Rp',
		'Rp.',
		'lima',
		'-5',
		'0',
		'0,00',
		'1.2345',
		'15.00.000',
		'1.000,555',
		'0.500',
		'0,500',
		'1e5',
		'1 500',
		'5km',
		'1500.',
		'1000000000000'
	])('refuses %s', (text) => {
		expect(id(text)).toBeUndefined();
		expect(en(text)).toBeUndefined();
	});

	it('keeps an empty field apart from a wrong one', () => {
		expect(id('')).toBeNull();
		expect(id('  ')).toBeNull();
	});

	it('reads back every amount as it is shown', () => {
		for (const value of [0.01, 0.5, 5.25, 12.5, 100, 1500, 1500.5, 25e6, 999999999999.99]) {
			for (const locale of ['id', 'en'] as const) {
				expect(readNumber(formatNumber(value, locale), undefined, locale)).toBe(value);
			}
		}
	});

	it('reads a whole percentage, where 0 is a real answer', () => {
		const percent = (text: string) => readNumber(text, wholePercent, 'id');
		expect([percent('0'), percent('75'), percent('100')]).toEqual([0, 75, 100]);
		for (const text of ['101', '-1', '7,5', '1.000', '7,0']) expect(percent(text)).toBeUndefined();
	});
});
