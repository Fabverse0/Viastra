import { expect, it } from 'vitest';
import { describeRule, describeSkipped } from './describe';

it.each([
	['FREQ=DAILY', '2027-01-04', 'Setiap hari'],
	['FREQ=WEEKLY', '2027-01-04', 'Setiap minggu, Senin'],
	['FREQ=WEEKLY;BYDAY=MO,TH', '2027-01-05', 'Setiap minggu, Senin, Kamis'],
	['FREQ=MONTHLY;INTERVAL=2', '2027-01-31', 'Setiap 2 bulan, tanggal 31'],
	['FREQ=YEARLY;UNTIL=20301231', '2027-01-04', 'Setiap tahun, 4 Januari, sampai 31 Des 2030'],
	['FREQ=MONTHLY;BYDAY=2MO', '2027-01-04', 'Aturan khusus']
])('describes %s from %s', (rule, start, expected) => {
	expect(describeRule(rule, start)).toBe(expected);
});

it('does not name a day without a start', () => {
	expect(describeRule('FREQ=MONTHLY', '')).toBe('Setiap bulan');
});

it.each([
	['MONTHLY', '2027-01-31', 'Bulan yang tidak punya tanggal 31 dilewati.'],
	['MONTHLY', '2027-01-29', 'Bulan yang tidak punya tanggal 29 dilewati.'],
	['MONTHLY', '2027-01-28', undefined],
	['YEARLY', '2028-02-29', 'Tahun yang tidak punya tanggal 29 Februari dilewati.'],
	['YEARLY', '2028-03-29', undefined],
	['WEEKLY', '2027-01-31', undefined]
] as const)('says what a %s rule from %s skips', (frequency, start, expected) => {
	expect(describeSkipped(frequency, start)).toBe(expected);
});
