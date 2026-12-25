import { expect, it } from 'vitest';
import { clearPersonal, personalKey } from './personal';

function fakeStorage(entries: Record<string, string>) {
	const data = new Map(Object.entries(entries));
	return {
		get length() {
			return data.size;
		},
		key: (index: number) => [...data.keys()][index] ?? null,
		removeItem: (key: string) => void data.delete(key),
		keys: () => [...data.keys()]
	};
}

it('keeps what two people write apart', () => {
	expect(personalKey('a', 'log')).not.toBe(personalKey('b', 'log'));
});

it('removes everything personal and nothing else', () => {
	const storage = fakeStorage({
		[personalKey('a', 'log-2027-01-04')]: 'x',
		language: 'id',
		[personalKey('a', 'log-2027-01-05')]: 'y',
		[personalKey('b', 'note')]: 'z'
	});
	clearPersonal([storage]);
	expect(storage.keys()).toEqual(['language']);
});

it('does not fail when the browser refuses storage', () => {
	const refused = {
		get length(): number {
			throw new Error('denied');
		},
		key: () => null,
		removeItem: () => undefined
	};
	expect(() => clearPersonal([refused])).not.toThrow();
});
