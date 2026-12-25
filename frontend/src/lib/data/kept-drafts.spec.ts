import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { draftStore, forgetDrafts } from './kept-drafts';

const kept = { fields: { note: 'typed' }, over: { note: '""' } };

function fakeStorage(items = new Map<string, string>()) {
	return {
		items,
		get length() {
			return items.size;
		},
		key: (index: number) => [...items.keys()][index] ?? null,
		getItem: (key: string) => items.get(key) ?? null,
		setItem: (key: string, value: string) => void items.set(key, value),
		removeItem: (key: string) => void items.delete(key)
	};
}

let storage: ReturnType<typeof fakeStorage>;
beforeEach(() => vi.stubGlobal('localStorage', (storage = fakeStorage())));
afterEach(() => vi.unstubAllGlobals());

it('keeps a draft per user and name', () => {
	draftStore('me', 'log.2027-01-04').write(kept);
	expect(draftStore('me', 'log.2027-01-04').read()).toEqual(kept);
	expect(draftStore('me', 'log.2027-01-05').read()).toBeUndefined();
	expect(draftStore('you', 'log.2027-01-04').read()).toBeUndefined();
	draftStore('me', 'log.2027-01-04').write(undefined);
	expect(storage.items.size).toBe(0);
});

it('forgets all drafts of the user who signs out, and stores nothing after that', () => {
	storage.items.set('theme', 'x');
	const open = draftStore('me', 'log.a');
	open.write(kept);
	draftStore('me', 'log.b').write(kept);
	draftStore('you', 'log.a').write(kept);
	forgetDrafts('me');
	open.write(kept);
	expect(storage.items.get('theme')).toBe('x');
	expect(draftStore('you', 'log.a').read()).toEqual(kept);
	expect(draftStore('me', 'log.a').read()).toBeUndefined();
	expect(draftStore('me', 'log.b').read()).toBeUndefined();
	draftStore('me', 'log.a').write(kept);
	expect(draftStore('me', 'log.a').read()).toEqual(kept);
});

it('stops a draft in a different tab from writing after sign-out', async () => {
	const oldTab = draftStore('me', 'log.a');
	oldTab.write(kept);
	vi.resetModules();
	const otherTab = await import('./kept-drafts');
	otherTab.forgetDrafts('me');

	oldTab.write(kept);
	expect(otherTab.draftStore('me', 'log.a').read()).toBeUndefined();
});

it.each(['{', '5', 'null', '{"fields":1}', '{"fields":{}}'])(
	'ignores the broken text %s',
	(text) => {
		storage.items.set('viastra.draft.me.log.a', text);
		expect(draftStore('me', 'log.a').read()).toBeUndefined();
	}
);

it('survives a full storage', () => {
	storage.setItem = () => {
		throw new DOMException('full', 'QuotaExceededError');
	};
	expect(() => draftStore('me', 'log.a').write(kept)).not.toThrow();
});

it('survives a blocked storage', () => {
	vi.stubGlobal('localStorage', undefined);
	const store = draftStore('me', 'log.a');
	expect(() => store.write(kept)).not.toThrow();
	expect(store.read()).toBeUndefined();
	expect(() => forgetDrafts('me')).not.toThrow();
});
