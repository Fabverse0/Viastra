import { baseLocale, getLocale, setLocale, type Locale } from '#lib/paraglide/runtime.js';

const KEY = 'viastra-locale-adopted';
const app = {
	get: getLocale,
	set(locale: Locale) {
		void setLocale(locale, { reload: false });
		document.documentElement.lang = locale;
	}
};

// A device takes the account's language once, while it is still on the default; then its own choice stays.
export function adoptAccountLocale(
	account: string,
	storage: Pick<Storage, 'getItem' | 'setItem'> = localStorage,
	language: { get: () => Locale; set: (locale: Locale) => void } = app
) {
	if (storage.getItem(KEY)) return;
	storage.setItem(KEY, '1');
	if (language.get() === baseLocale && account === 'en') language.set('en');
}
