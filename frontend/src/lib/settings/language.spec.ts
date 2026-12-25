import { describe, expect, it } from 'vitest';
import { adoptAccountLocale } from './language';

function device(language: 'id' | 'en') {
	const stored = new Map<string, string>();
	return {
		language,
		storage: {
			getItem: (key: string) => stored.get(key) ?? null,
			setItem: (key: string, value: string) => void stored.set(key, value)
		},
		open(account: string) {
			adoptAccountLocale(account, this.storage, {
				get: () => this.language,
				set: (next) => (this.language = next)
			});
			return this.language;
		}
	};
}

describe('the language on opening the app', () => {
	it('takes the account language on a device that has not chosen', () => {
		expect(device('id').open('en')).toBe('en');
	});
	it('keeps a language that was chosen on this device', () => {
		expect(device('en').open('id')).toBe('en');
	});
	it('does so only once, so that a later choice stays', () => {
		const phone = device('id');
		phone.open('en');
		phone.language = 'id';
		expect(phone.open('en')).toBe('id');
		const laptop = device('id');
		laptop.open('id');
		expect(laptop.open('en')).toBe('id');
	});
});
