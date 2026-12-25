import { describe, expect, it } from 'vitest';
import { formatNumber } from './numbers';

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
