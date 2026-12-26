import { getLocale } from '#lib/paraglide/runtime.js';

/** Writes at most two decimals, the most that the backend stores. */
export function formatNumber(value: number, locale = getLocale()): string {
	return new Intl.NumberFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		maximumFractionDigits: 2
	}).format(value);
}

export type NumberLimits = { min: number; max: number; decimals: number };

/** What the backend accepts for a target, an entry and a price. */
export const amount: NumberLimits = { min: 0.01, max: 999_999_999_999.99, decimals: 2 };
export const wholePercent: NumberLimits = { min: 0, max: 100, decimals: 0 };

/** Without spaces around it, and without the currency that a copied price starts with. */
const bare = (text: string) => text.trim().replace(/^rp\.?\s*/i, '');
const groupMark = (locale: string) => (locale === 'en' ? ',' : '.');

/**
 * The two numbers that a text can mean. "1,500" is 1,500 in English, but someone who uses the app in
 * Indonesian may as well mean 1.5. Undefined when there is no doubt.
 */
export function twoReadings(
	text: string,
	locale = getLocale()
): { grouped: string; decimal: string } | undefined {
	const [, whole, mark, rest] = /^([1-9]\d{0,2})([.,])(\d{3})$/.exec(bare(text)) ?? [];
	if (mark === undefined || mark === groupMark(locale)) return undefined;
	const decimals = rest.replace(/0+$/, '');
	return {
		grouped: whole + groupMark(locale) + rest,
		decimal: decimals ? whole + mark + decimals : whole
	};
}

/**
 * Reads a number as people write it, with "." and "," in either role as long as it can only mean one
 * thing. Null when the text is empty, undefined when it is not a number within the limits.
 */
export function readNumber(
	text: string,
	{ min, max, decimals }: NumberLimits = amount,
	locale = getLocale()
): number | null | undefined {
	if (!text.trim()) return null;
	const typed = bare(text);
	if (twoReadings(typed, locale)) return undefined;
	const grouped = /^([1-9]\d{0,2}(?:([.,])\d{3})(?:\2\d{3})*)(?:(?!\2)[.,](\d+))?$/.exec(typed);
	const plain = /^(\d+)(?:[.,](\d+))?$/.exec(typed);
	const [whole, rest = ''] = grouped ? [grouped[1], grouped[3]] : [plain?.[1], plain?.[2]];
	if (whole === undefined || rest.length > decimals) return undefined;
	const value = Number(`${whole.replace(/[.,]/g, '')}.${rest || 0}`);
	return value >= min && value <= max ? value : undefined;
}
