import { getLocale } from '#lib/paraglide/runtime.js';

/** Writes at most two decimals, the most that the backend stores. */
export function formatNumber(value: number, locale = getLocale()): string {
	return new Intl.NumberFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		maximumFractionDigits: 2
	}).format(value);
}
